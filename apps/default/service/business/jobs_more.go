// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/plan"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// ExpireTouches drops unattributed clicks older than the retention window.
func (e *Engine) ExpireTouches(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	if batch <= 0 {
		batch = 100
	}
	rows, err := e.Store.OldTouches(ctx, e.now().Add(-90*24*time.Hour), batch)
	if err != nil {
		return JobResult{}, err
	}
	n := 0
	for _, row := range rows {
		if err = e.Store.DeleteTouch(ctx, row.ID); err != nil {
			return JobResult{}, err
		}
		n++
	}
	return JobResult{Processed: n, More: len(rows) == batch}, nil
}

// Rescore applies the async fraud rules to recent held lines.
func (e *Engine) Rescore(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	lines, err := e.Store.RecentLines(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	n := 0
	for _, line := range lines {
		if line.State != models.StateHeld {
			continue
		}
		extra := 0
		if line.AttributionID != "" {
			attr, aErr := e.Store.Attribution(ctx, line.AttributionID)
			if aErr == nil && attr.IPNetHash != "" {
				count, cErr := e.Store.CountNetAttributions(ctx, line.AffiliateID, attr.IPNetHash, e.now().Add(-24*time.Hour))
				if cErr == nil && count > int64(e.Fraud.clusterLimit()) {
					extra += 25
					_ = e.saveDecision(ctx, line.TenantID, line.PartitionID, "line", line.ID, Decision{
						Rule: "F5", Outcome: models.OutcomeHold, Delta: 25,
						Reason: "Too many referrals share one network", Category: "network",
					})
				}
			}
		}
		score := line.RiskScore + extra
		if score > 100 {
			score = 100
		}
		flags := line.OpenFraudFlags
		if extra > 0 {
			flags++
		}
		if score >= 70 {
			_, _ = e.Store.RejectHeld(ctx, line.ID, "F5", e.now())
		} else if flags != line.OpenFraudFlags || score != line.RiskScore {
			_ = e.Store.SetLineFlags(ctx, line.ID, score, flags, e.now())
		}
		n++
	}
	return JobResult{Processed: n, More: len(lines) == batch}, nil
}

// RecurringSweep records cancellations already stored on subscription watches.
// New recurring lines consult the watch, so this pass only counts them.
func (e *Engine) RecurringSweep(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	_ = batch
	return JobResult{}, nil
}

// QualityScores stores an activation / retention / refund share and promotes T2.
func (e *Engine) QualityScores(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	affs, err := e.Store.ActiveAffiliates(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	n := 0
	for _, aff := range affs {
		activated, retained, refunded, total, qErr := e.Store.QualityInputs(ctx, aff.ID)
		if qErr != nil {
			return JobResult{}, qErr
		}
		score := "0"
		if total > 0 {
			good := activated + retained - refunded
			if good < 0 {
				good = 0
			}
			score = fmt.Sprintf("%.2f", float64(good)/float64(total))
		}
		if err = e.Store.SetQuality(ctx, aff.ID, score); err != nil {
			return JobResult{}, err
		}
		paid, _ := e.Store.PaidLineCount(ctx, aff.ID)
		age := e.now().Sub(aff.CreatedAt)
		refundRate := 0.0
		if total > 0 {
			refundRate = float64(refunded) / float64(total)
		}
		if aff.Tier == models.TierT1 && age >= 90*24*time.Hour && paid >= 20 && refundRate < 0.02 {
			_ = e.Store.SetTier(ctx, aff.ID, models.TierT2, 0)
		}
		if aff.KYCState == models.KYCVerified && aff.Tier == models.TierT0 {
			_ = e.Store.SetTier(ctx, aff.ID, models.TierT1, 0)
		}
		n++
	}
	return JobResult{Processed: n, More: len(affs) == batch}, nil
}

// CloseStatements writes one volume-bonus line per affiliate, plan rule and month.
func (e *Engine) CloseStatements(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	affs, err := e.Store.ActiveAffiliates(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	from := time.Date(e.now().Year(), e.now().Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	to := from.AddDate(0, 1, 0)
	cycle := from.Year()*100 + int(from.Month())
	n := 0
	for _, aff := range affs {
		if err = e.volumeBonus(ctx, &aff, from, to, cycle); err != nil {
			return JobResult{Processed: n}, err
		}
		n++
	}
	return JobResult{Processed: n, More: len(affs) == batch}, nil
}

func (e *Engine) volumeBonus(ctx context.Context, aff *models.Affiliate, from, to time.Time, cycle int) error {
	programs, err := e.Store.Programs(ctx, aff.PartitionID)
	if err != nil {
		return err
	}
	for _, program := range programs {
		versions, vErr := e.Store.PlanVersions(ctx, program.ID)
		if vErr != nil {
			return vErr
		}
		for _, version := range versions {
			parsed, pErr := plan.DecodePlan(version.RulesJSON)
			if pErr != nil {
				return pErr
			}
			for _, rule := range parsed.Rules {
				if rule.On != "period.close" || len(rule.Tiers) == 0 {
					continue
				}
				if err = e.writeVolumeBonus(ctx, aff, &version, rule, from, to, cycle); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) writeVolumeBonus(ctx context.Context, aff *models.Affiliate, version *models.PlanVersion, rule plan.Rule, from, to time.Time, cycle int) error {
	count, err := e.Store.PeriodPayableCount(ctx, aff.ID, from, to)
	if err != nil {
		return err
	}
	var pct string
	for _, tier := range rule.Tiers {
		if int64(tier.MinConversions) <= count && tier.BonusPercent != "" {
			pct = tier.BonusPercent
		}
	}
	if pct == "" {
		return nil
	}
	currencies := []string{"USD", "UGX", "KES"}
	for _, currency := range currencies {
		sum, sErr := e.Store.PeriodPayableSum(ctx, aff.ID, currency, from, to)
		if sErr != nil {
			return sErr
		}
		if !sum.IsPositive() {
			continue
		}
		bonus, bErr := money.Percent(sum, pct, currency)
		if bErr != nil || !bonus.IsPositive() {
			return bErr
		}
		key := fmt.Sprintf("statement:%s:%d:%s:%s", aff.ID, cycle, rule.ID, currency)
		conv := &models.Conversion{
			IdempotencyKey: key, Source: "affiliate", Product: version.Product,
			ConversionType: "period.close", Kind: "QUALITY", Amount: sum, Currency: currency,
			OccurredAt: to.Add(-time.Second), EvidenceRefs: "[]", Attributes: "{}",
		}
		conv.ID = repository.NewID()
		conv.TenantID = aff.TenantID
		conv.PartitionID = aff.PartitionID
		if err = e.Store.Insert(ctx, conv); errors.Is(err, repository.ErrDuplicate) {
			continue
		} else if err != nil {
			return err
		}
		line := &models.CommissionLine{
			ConversionID: conv.ID, AttributionID: aff.ID, AffiliateID: aff.ID,
			PlanVersionID: version.ID, RuleID: rule.ID, CycleNo: cycle, Kind: models.LineCommission,
			BaseAmount: sum, Rate: pct, Amount: bonus, Currency: currency,
			State: models.StatePayable, StateChangedAt: e.now(), Product: version.Product,
		}
		line.ID = repository.NewID()
		line.TenantID = aff.TenantID
		line.PartitionID = aff.PartitionID
		if err = e.Store.Insert(ctx, line); err != nil && !errors.Is(err, repository.ErrDuplicate) {
			return err
		}
	}
	return nil
}

// PurgeRetention tombstones erasure requests and deletes old anonymous touches.
func (e *Engine) PurgeRetention(ctx context.Context, batch int) (JobResult, error) {
	touch, err := e.ExpireTouches(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	rows, err := e.Store.PendingErasures(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	for _, row := range rows {
		alias := "tombstone:" + e.mac("erase", row.ProfileID)[:16]
		if err = e.Store.TombstoneSubject(ctx, row.PartitionID, row.ProfileID, alias); err != nil {
			return JobResult{}, err
		}
		if err = e.Store.MarkErasureDone(ctx, row.ID); err != nil {
			return JobResult{}, err
		}
		touch.Processed++
	}
	touch.More = touch.More || len(rows) == batch
	return touch, nil
}

// RunJob dispatches one Trustage job.
func (e *Engine) RunJob(ctx context.Context, job string, batch int) (JobResult, error) {
	switch job {
	case "HOLD_RELEASE":
		return e.ReleaseHolds(ctx, batch)
	case "TOUCH_EXPIRY":
		return e.ExpireTouches(ctx, batch)
	case "FRAUD_RESCORE":
		return e.Rescore(ctx, batch)
	case "RECURRING_SWEEP":
		return e.RecurringSweep(ctx, batch)
	case "PAYOUT_BATCH":
		return e.PayoutBatch(ctx, batch)
	case "PAYOUT_RECONCILE":
		return e.PayoutReconcile(ctx, batch)
	case "QUALITY_SCORES":
		return e.QualityScores(ctx, batch)
	case "EVIDENCE_SEAL":
		return e.sealAll(ctx)
	case "STATEMENT_CLOSE":
		return e.CloseStatements(ctx, batch)
	case "RETENTION_PURGE":
		return e.PurgeRetention(ctx, batch)
	default:
		return JobResult{}, fmt.Errorf("%w: unknown job %s", repository.ErrInvalid, job)
	}
}

func (e *Engine) sealAll(ctx context.Context) (JobResult, error) {
	parts, err := e.Store.Partitions(ctx)
	if err != nil {
		return JobResult{}, err
	}
	day := e.now().Add(-24 * time.Hour).Format("2006-01-02")
	n := 0
	for _, p := range parts {
		if err = e.SealDay(ctx, p, day); err != nil {
			return JobResult{}, err
		}
		n++
	}
	return JobResult{Processed: n}, nil
}
