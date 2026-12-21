// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/plan"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// Accept stores a conversion and writes the commission lines it earns.
func (e *Engine) Accept(ctx context.Context, ev Event) (AcceptResult, error) {
	if err := ctx.Err(); err != nil {
		return AcceptResult{}, err
	}
	if ev.IdempotencyKey == "" || ev.PartitionID == "" {
		return AcceptResult{}, fmt.Errorf("%w: idempotency key and partition are required", repository.ErrInvalid)
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = e.now()
	}
	if existing, err := e.Store.ConversionByKey(ctx, ev.PartitionID, ev.IdempotencyKey); err == nil {
		lines, lErr := e.Store.LinesByConversion(ctx, existing.ID)
		if lErr != nil {
			return AcceptResult{}, lErr
		}
		if len(lines) > 0 || ev.SubjectProfileID == "" {
			return AcceptResult{ConversionID: existing.ID, Duplicate: true, Lines: len(lines)}, nil
		}
		ev = eventFromRow(existing, ev)
		n, aErr := e.writeLines(ctx, existing, ev)
		return AcceptResult{ConversionID: existing.ID, Duplicate: true, Lines: n}, aErr
	} else if !errors.Is(err, repository.ErrNotFound) {
		return AcceptResult{}, err
	}
	if strings.EqualFold(ev.Kind, "REVERSAL") {
		return e.reverse(ctx, ev)
	}
	row := e.conversionRow(ev)
	if err := e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		return e.Accept(ctx, ev)
	} else if err != nil {
		return AcceptResult{}, err
	}
	n, err := e.writeLines(ctx, row, ev)
	return AcceptResult{ConversionID: row.ID, Lines: n}, err
}

func eventFromRow(row *models.Conversion, ev Event) Event {
	ev.SubjectProfileID = row.SubjectProfileID
	ev.Product = row.Product
	ev.ConversionType = row.ConversionType
	ev.Kind = row.Kind
	ev.Amount = row.Amount
	ev.Currency = row.Currency
	ev.OccurredAt = row.OccurredAt
	ev.SubscriptionID = row.SubscriptionID
	ev.PaymentRoute = row.PaymentRoute
	ev.BillingPlan = row.BillingPlan
	return ev
}

func (e *Engine) conversionRow(ev Event) *models.Conversion {
	refs, _ := json.Marshal(ev.Evidence)
	if len(refs) == 0 || string(refs) == "null" {
		refs = []byte("[]")
	}
	attrs, _ := json.Marshal(map[string]string{
		"program": ev.ProgramKey, "route": ev.PaymentRoute, "country": ev.Country,
		"instrument": ev.Instrument, "billing_plan": ev.BillingPlan,
	})
	row := &models.Conversion{
		IdempotencyKey: ev.IdempotencyKey, Source: ev.Source, Product: ev.Product,
		ConversionType: ev.ConversionType, Kind: ev.Kind, SubjectProfileID: ev.SubjectProfileID,
		Amount: ev.Amount, Tax: ev.Tax, Currency: ev.Currency, SubscriptionID: ev.SubscriptionID,
		ReversalReason: ev.ReversalReason, OccurredAt: ev.OccurredAt,
		EvidenceRefs: string(refs), Attributes: string(attrs),
		PaymentRoute: normRoute(ev.PaymentRoute), BillingPlan: ev.BillingPlan,
	}
	row.ID = repository.NewID()
	row.TenantID = ev.TenantID
	row.PartitionID = ev.PartitionID
	return row
}

func (e *Engine) writeLines(ctx context.Context, conv *models.Conversion, ev Event) (int, error) {
	if ev.SubjectProfileID == "" {
		return 0, nil
	}
	program, err := e.findProgram(ctx, ev)
	if err != nil {
		return 0, err
	}
	attr, err := e.Store.ActiveAttribution(ctx, program.ID, ev.SubjectProfileID)
	if errors.Is(err, repository.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if err = e.Store.SetConversionAttribution(ctx, conv.ID, attr.ID); err != nil {
		return 0, err
	}
	conv.AttributionID = attr.ID
	if strings.EqualFold(ev.Kind, "QUALITY") {
		if err = e.releaseGates(ctx, program, attr, ev); err != nil {
			return 0, err
		}
	}
	aff, err := e.Store.Affiliate(ctx, attr.AffiliateID)
	if err != nil {
		return 0, err
	}
	versions, err := e.Store.PlanVersions(ctx, program.ID)
	if err != nil {
		return 0, err
	}
	decisions := e.conversionFraud(ctx, aff, ev)
	decisions = append(decisions, e.geoFraud(program, ev)...)
	written := 0
	for _, version := range versions {
		parsed, pErr := plan.DecodePlan(version.RulesJSON)
		if pErr != nil {
			return written, pErr
		}
		if !planApplies(parsed, ev) {
			continue
		}
		for _, rule := range parsed.Rules {
			if rule.On != ev.ConversionType {
				continue
			}
			if blockBounty(decisions) && !strings.EqualFold(ev.Kind, "MONETARY") {
				continue
			}
			ok, sErr := e.skipRule(ctx, attr, aff, rule, ev)
			if sErr != nil {
				return written, sErr
			}
			if ok {
				continue
			}
			line, bErr := e.buildLine(ctx, conv, attr, aff, &version, rule, ev, decisions)
			if bErr != nil {
				return written, bErr
			}
			if line == nil {
				continue
			}
			if err = e.Store.Insert(ctx, line); errors.Is(err, repository.ErrDuplicate) {
				continue
			} else if err != nil {
				return written, err
			}
			written++
			_ = e.appendEvidence(ctx, ev.TenantID, ev.PartitionID, aff.ID, "commission", line.ID, map[string]string{
				"rule": line.RuleID, "amount": line.Amount.String(), "state": line.State, "currency": line.Currency,
			})
			e.publish(ctx, "affiliate.commission.state_changed", map[string]string{"id": line.ID, "state": line.State})
		}
	}
	for _, d := range decisions {
		_ = e.saveDecision(ctx, ev.TenantID, ev.PartitionID, "conversion", conv.ID, d)
	}
	e.publish(ctx, "affiliate.conversion.accepted", map[string]string{"id": conv.ID})
	return written, nil
}

func (e *Engine) findProgram(ctx context.Context, ev Event) (*models.Program, error) {
	if ev.ProgramKey != "" {
		return e.programByKey(ctx, ev.PartitionID, ev.ProgramKey)
	}
	programs, err := e.Store.Programs(ctx, ev.PartitionID)
	if err != nil {
		return nil, err
	}
	for _, p := range programs {
		var keys []string
		_ = json.Unmarshal([]byte(p.ProductKeys), &keys)
		for _, k := range keys {
			if k == ev.Product {
				return &p, nil
			}
		}
		if p.Key == ev.Product {
			return &p, nil
		}
	}
	return nil, fmt.Errorf("%w: no program for product %s", repository.ErrNotFound, ev.Product)
}

func planApplies(p plan.Plan, ev Event) bool {
	if p.AppliesTo.Product != "" && ev.Product != "" && p.AppliesTo.Product != ev.Product {
		return false
	}
	if len(p.AppliesTo.BillingPlans) == 0 || ev.BillingPlan == "" {
		return true
	}
	for _, b := range p.AppliesTo.BillingPlans {
		if b == ev.BillingPlan {
			return true
		}
	}
	return false
}

func (e *Engine) skipRule(ctx context.Context, attr *models.Attribution, aff *models.Affiliate, rule plan.Rule, ev Event) (bool, error) {
	if rule.Recurring != nil && ev.SubscriptionID != "" {
		watch, err := e.Store.Watch(ctx, ev.SubscriptionID)
		if err == nil && watch.Cancelled {
			return true, nil
		}
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return false, err
		}
	}
	maxCycle, err := e.Store.MaxCycle(ctx, attr.ID, rule.ID)
	if err != nil {
		return false, err
	}
	if rule.OncePer == "subject" && maxCycle >= 1 {
		return true, nil
	}
	if rule.FirstPurchaseOnly && maxCycle >= 1 {
		return true, nil
	}
	if rule.Recurring != nil && rule.Recurring.Cycles > 0 && maxCycle >= rule.Recurring.Cycles {
		return true, nil
	}
	if rule.Recurring != nil && rule.Recurring.Months > 0 {
		limit := attr.FrozenAt.AddDate(0, rule.Recurring.Months, 0)
		if ev.OccurredAt.After(limit) {
			return true, nil
		}
	}
	_ = aff
	return false, nil
}

func (e *Engine) buildLine(ctx context.Context, conv *models.Conversion, attr *models.Attribution, aff *models.Affiliate, version *models.PlanVersion, rule plan.Rule, ev Event, decisions []Decision) (*models.CommissionLine, error) {
	amt, rate, err := payAmount(rule, ev.Currency, ev.Amount)
	if err != nil || !amt.IsPositive() {
		return nil, err
	}
	cycle, err := e.Store.MaxCycle(ctx, attr.ID, rule.ID)
	if err != nil {
		return nil, err
	}
	cycle++
	parsed, _ := plan.DecodePlan(version.RulesJSON)
	route := normRoute(ev.PaymentRoute)
	days := e.holdFor(parsed.HoldDays, route, aff, strings.EqualFold(ev.Kind, "QUALITY"))
	holdUntil := ev.OccurredAt.Add(time.Duration(days) * 24 * time.Hour)
	reason := route
	var gateDeadline *time.Time
	var until *time.Time
	state := models.StateHeld
	flags := 0
	if rule.Gate != nil && !e.gateMet(ctx, attr.ID, rule.Gate, ev.OccurredAt) {
		reason = "gate:" + strings.Join(rule.Gate.Requires, ",")
		deadline := ev.OccurredAt.Add(time.Duration(rule.Gate.WithinDays) * 24 * time.Hour)
		gateDeadline = &deadline
		until = nil
	} else {
		until = &holdUntil
	}
	score := scoreOf(decisions)
	if hardReject(decisions) || score >= 70 {
		state = models.StateRejected
		reason = "fraud"
	} else if score >= 30 && (aff.Tier != models.TierT2 || score >= 40) {
		flags = 1
		if err = e.ensureReview(ctx, conv, "score"); err != nil {
			return nil, err
		}
	}
	if aff.FraudHold && state != models.StateRejected {
		flags = 1
		state = models.StateHeld
		if err = e.ensureReview(ctx, conv, "F9"); err != nil {
			return nil, err
		}
	}
	line := &models.CommissionLine{
		ConversionID: conv.ID, AttributionID: attr.ID, AffiliateID: aff.ID, PlanVersionID: version.ID,
		RuleID: rule.ID, CycleNo: cycle, Kind: models.LineCommission, BaseAmount: ev.Amount, Rate: rate,
		Amount: amt, Currency: ev.Currency, State: state, StateChangedAt: e.now(),
		HoldUntil: until, HoldReason: reason, GateDeadline: gateDeadline, RiskScore: score,
		OpenFraudFlags: flags, Product: ev.Product, PaymentRoute: route,
		ConversionType: ev.ConversionType, ReferralAlias: attr.ReferralAlias,
	}
	line.ID = repository.NewID()
	line.TenantID = conv.TenantID
	line.PartitionID = conv.PartitionID
	return line, nil
}

func (e *Engine) holdFor(planDays map[string]int, route string, aff *models.Affiliate, bounty bool) int {
	key := route
	if bounty {
		key = "bounty"
	}
	base := e.Holds.For(key)
	if bounty {
		base = e.Holds.For("bounty")
	}
	if planDays != nil {
		if v, ok := planDays[key]; ok && v > 0 {
			base = v
		} else if bounty {
			if v, ok := planDays["mobile_money"]; ok && v > 0 {
				base = v
			}
		}
	}
	switch aff.Tier {
	case models.TierT0:
		return base + 14
	case models.TierT2:
		half := base / 2
		if half < 1 {
			return 1
		}
		return half
	case models.TierT3:
		if aff.ContractHoldDays > 0 {
			return aff.ContractHoldDays
		}
	}
	return base
}

func (e *Engine) gateMet(ctx context.Context, attributionID string, gate *plan.Gate, occurred time.Time) bool {
	since := occurred.Add(-time.Duration(gate.WithinDays) * 24 * time.Hour)
	for _, req := range gate.Requires {
		ok, err := e.Store.SubjectHasType(ctx, attributionID, req, since)
		if err != nil || !ok {
			return false
		}
	}
	return true
}

func (e *Engine) releaseGates(ctx context.Context, program *models.Program, attr *models.Attribution, ev Event) error {
	lines, err := e.Store.GatedLines(ctx, attr.ID)
	if err != nil {
		return err
	}
	aff, err := e.Store.Affiliate(ctx, attr.AffiliateID)
	if err != nil {
		return err
	}
	for _, line := range lines {
		version, vErr := e.Store.PlanVersionByID(ctx, line.PlanVersionID)
		if vErr != nil {
			return vErr
		}
		parsed, pErr := plan.DecodePlan(version.RulesJSON)
		if pErr != nil {
			return pErr
		}
		var rule *plan.Rule
		for i := range parsed.Rules {
			if parsed.Rules[i].ID == line.RuleID {
				rule = &parsed.Rules[i]
				break
			}
		}
		if rule == nil || rule.Gate == nil {
			continue
		}
		if !e.gateMet(ctx, attr.ID, rule.Gate, ev.OccurredAt) {
			continue
		}
		days := e.holdFor(parsed.HoldDays, normRoute(line.PaymentRoute), aff, false)
		until := e.now().Add(time.Duration(days) * 24 * time.Hour)
		_, err = e.Store.ClearGate(ctx, line.ID, until, line.PaymentRoute, e.now())
		if err != nil {
			return err
		}
	}
	_ = program
	return nil
}

func (e *Engine) ensureReview(ctx context.Context, conv *models.Conversion, reason string) error {
	row := &models.ReviewItem{SubjectID: conv.ID, Reason: reason, State: models.ReviewOpen}
	row.ID = repository.NewID()
	row.TenantID = conv.TenantID
	row.PartitionID = conv.PartitionID
	err := e.Store.Insert(ctx, row)
	if errors.Is(err, repository.ErrDuplicate) {
		return nil
	}
	return err
}

func (e *Engine) conversionFraud(ctx context.Context, aff *models.Affiliate, ev Event) []Decision {
	var out []Decision
	if ev.Instrument != "" {
		match, err := e.Store.AffiliateInstrument(ctx, aff.ID, ev.Instrument)
		if err == nil && match {
			out = append(out, Decision{Rule: "F2", Outcome: models.OutcomeReject, Hard: true,
				Reason: "The payment method matches the partner's own", Category: "payment method"})
		}
	}
	if aff.FraudHold || (aff.Tier == models.TierT0 && ev.ReversalReason == "CHARGEBACK") {
		out = append(out, Decision{Rule: "F9", Outcome: models.OutcomeHold, Delta: 25,
			Reason: "Refunds or chargebacks on this partner need a review", Category: "refunds"})
	}
	return out
}

func payAmount(rule plan.Rule, currency string, base decimalx.Decimal) (decimalx.Decimal, string, error) {
	if rule.Pay == nil {
		return decimalx.Zero(), "", nil
	}
	if flat, ok := rule.Pay.Flat[currency]; ok && flat != "" {
		amt, err := money.Parse(flat)
		if err != nil {
			return decimalx.Zero(), "", err
		}
		return money.RoundHalfEven(amt, currency), "flat", nil
	}
	if rule.Pay.Percent != "" {
		amt, err := money.Percent(base, rule.Pay.Percent, currency)
		if err != nil {
			return decimalx.Zero(), "", err
		}
		if max, ok := rule.Pay.Max[currency]; ok && max != "" {
			cap, cErr := money.Parse(max)
			if cErr != nil {
				return decimalx.Zero(), "", cErr
			}
			if amt.GreaterThan(cap) {
				amt = money.RoundHalfEven(cap, currency)
			}
		}
		return amt, rule.Pay.Percent, nil
	}
	return decimalx.Zero(), "", nil
}
