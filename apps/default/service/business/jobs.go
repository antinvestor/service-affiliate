// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"errors"
	"fmt"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/plan"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// JobResult is one Trustage pass.
type JobResult struct {
	Processed int
	More      bool
}

// ReleaseHolds moves due lines to payable, clips caps, and rejects expired gates.
func (e *Engine) ReleaseHolds(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	if batch <= 0 {
		batch = 100
	}
	now := e.now()
	due, err := e.Store.DueHeld(ctx, batch, now)
	if err != nil {
		return JobResult{}, err
	}
	n := 0
	for _, line := range due {
		if err = ctx.Err(); err != nil {
			return JobResult{Processed: n}, err
		}
		won, cErr := e.Store.ClaimHeld(ctx, line.ID, now)
		if cErr != nil {
			return JobResult{}, cErr
		}
		if !won {
			continue
		}
		n++
		if err = e.postPayable(ctx, &line); err != nil {
			return JobResult{}, err
		}
		if err = e.clipCap(ctx, line); err != nil {
			return JobResult{}, err
		}
		_ = e.appendEvidence(ctx, line.TenantID, line.PartitionID, line.AffiliateID, "payable", line.ID, map[string]string{
			"amount": line.Amount.String(), "currency": line.Currency,
		})
	}
	gates, err := e.Store.ExpiredGates(ctx, batch, now)
	if err != nil {
		return JobResult{}, err
	}
	for _, line := range gates {
		won, rErr := e.Store.RejectHeld(ctx, line.ID, "gate_expired", now)
		if rErr != nil {
			return JobResult{}, rErr
		}
		if won {
			n++
		}
	}
	return JobResult{Processed: n, More: len(due) == batch || len(gates) == batch}, nil
}

func (e *Engine) postPayable(ctx context.Context, line *models.CommissionLine) error {
	if e.Ledger == nil || !line.Amount.IsPositive() {
		return nil
	}
	id := ledgerRef("afc", line.ID)
	err := e.Ledger.Post(ctx, id, line.Currency,
		ledgerRef("afe", line.PartitionID+line.Currency),
		ledgerRef("afp", line.AffiliateID+line.Currency),
		line.Amount.String())
	if err != nil {
		return fmt.Errorf("ledger post %s: %w", id, err)
	}
	return e.Store.SetLedger(ctx, line.ID, id)
}

func (e *Engine) clipCap(ctx context.Context, line models.CommissionLine) error {
	if line.PlanVersionID == "" || line.AttributionID == "" {
		return nil
	}
	version, err := e.Store.PlanVersionByID(ctx, line.PlanVersionID)
	if err != nil {
		return err
	}
	parsed, err := plan.DecodePlan(version.RulesJSON)
	if err != nil {
		return err
	}
	var capAmt string
	for _, rule := range parsed.Rules {
		if rule.ID == line.RuleID && rule.Cap != nil {
			capAmt = rule.Cap.PerSubject[line.Currency]
		}
	}
	if capAmt == "" {
		return nil
	}
	cap, err := money.Parse(capAmt)
	if err != nil {
		return err
	}
	sum, err := e.Store.SumRule(ctx, line.AttributionID, line.RuleID, line.Currency)
	if err != nil {
		return err
	}
	if !sum.GreaterThan(cap) {
		return nil
	}
	excess := money.RoundHalfEven(sum.Sub(cap), line.Currency)
	cycle, err := e.Store.MaxCycle(ctx, line.AttributionID, "cap:"+line.RuleID)
	if err != nil {
		return err
	}
	return e.insertAdjustment(ctx, line, excess, cycle+1)
}

func (e *Engine) insertAdjustment(ctx context.Context, line models.CommissionLine, excess decimalx.Decimal, cycle int) error {
	row := &models.CommissionLine{
		ConversionID: line.ConversionID, AttributionID: line.AttributionID, AffiliateID: line.AffiliateID,
		PlanVersionID: line.PlanVersionID, RuleID: "cap:" + line.RuleID, CycleNo: cycle,
		Kind: models.LineAdjustment, BaseAmount: line.BaseAmount, Amount: excess.Neg(),
		Currency: line.Currency, State: models.StatePayable, StateChangedAt: e.now(),
		HoldReason: "cap", Product: line.Product, PaymentRoute: line.PaymentRoute,
		ReferralAlias: line.ReferralAlias,
	}
	row.ID = repository.NewID()
	row.TenantID = line.TenantID
	row.PartitionID = line.PartitionID
	if err := e.Store.Insert(ctx, row); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil
		}
		return err
	}
	return e.appendEvidence(ctx, line.TenantID, line.PartitionID, line.AffiliateID, "cap", row.ID, map[string]string{
		"amount": excess.Neg().String(), "currency": line.Currency,
	})
}
