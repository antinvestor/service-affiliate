// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

func (e *Engine) reverse(ctx context.Context, ev Event) (AcceptResult, error) {
	if ev.ReversesKey == "" {
		return AcceptResult{}, fmt.Errorf("%w: reversal requires reverses_key", repository.ErrInvalid)
	}
	original, err := e.Store.ConversionByKey(ctx, ev.PartitionID, ev.ReversesKey)
	if err != nil {
		return AcceptResult{}, fmt.Errorf("original conversion: %w", err)
	}
	row := e.conversionRow(ev)
	row.ReversesConversion = original.ID
	row.AttributionID = original.AttributionID
	row.SubjectProfileID = original.SubjectProfileID
	if row.Currency == "" {
		row.Currency = original.Currency
	}
	if err = e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		return e.Accept(ctx, ev)
	} else if err != nil {
		return AcceptResult{}, err
	}
	lines, err := e.Store.LinesByConversion(ctx, original.ID)
	if err != nil {
		return AcceptResult{}, err
	}
	whole := original.Amount
	if !whole.IsPositive() {
		whole = ev.Amount
	}
	part := ev.Amount
	if !part.IsPositive() {
		part = whole
	}
	written := 0
	for _, line := range lines {
		if line.Kind != models.LineCommission && line.Kind != models.LineRemainder {
			continue
		}
		if line.State == models.StateReversed || line.State == models.StateRejected {
			continue
		}
		n, rErr := e.reverseLine(ctx, row, line, part, whole, ev.ReversalReason)
		if rErr != nil {
			return AcceptResult{}, rErr
		}
		written += n
	}
	if strings.EqualFold(ev.ReversalReason, "CHARGEBACK") && original.AttributionID != "" {
		attr, aErr := e.Store.Attribution(ctx, original.AttributionID)
		if aErr == nil {
			_ = e.noteChargeback(ctx, attr, ev)
		}
	}
	return AcceptResult{ConversionID: row.ID, Lines: written}, nil
}

func (e *Engine) reverseLine(ctx context.Context, conv *models.Conversion, line models.CommissionLine, part, whole decimalx.Decimal, reason string) (int, error) {
	claw := money.Share(line.Amount, part, whole, line.Currency)
	if !claw.IsPositive() {
		return 0, nil
	}
	wasPaid := line.State == models.StatePaid || line.State == models.StateInPayout
	wasPayable := line.State == models.StatePayable
	won, err := e.Store.MarkReversed(ctx, line.ID, e.now())
	if err != nil || !won {
		return 0, err
	}
	negState := models.StateReversed
	if wasPaid {
		negState = models.StatePayable
	}
	neg := e.childLine(line, conv, "rev:"+line.RuleID, models.LineReversal, claw.Neg(), negState, line.ID)
	if err = e.Store.Insert(ctx, neg); err != nil && !errors.Is(err, repository.ErrDuplicate) {
		return 0, err
	}
	written := 1
	remainder := money.RoundHalfEven(line.Amount.Sub(claw), line.Currency)
	if remainder.IsPositive() {
		restState := models.StateHeld
		if wasPayable || wasPaid {
			restState = models.StatePayable
		}
		rest := e.childLine(line, conv, line.RuleID, models.LineRemainder, remainder, restState, "")
		rest.HoldUntil = line.HoldUntil
		rest.HoldReason = line.HoldReason
		rest.GateDeadline = line.GateDeadline
		if err = e.Store.Insert(ctx, rest); err != nil && !errors.Is(err, repository.ErrDuplicate) {
			return written, err
		}
		written++
	}
	_ = e.appendEvidence(ctx, conv.TenantID, conv.PartitionID, line.AffiliateID, "reversal", neg.ID, map[string]string{
		"of": line.ID, "amount": claw.Neg().String(), "reason": reason,
	})
	return written, nil
}

func (e *Engine) childLine(src models.CommissionLine, conv *models.Conversion, ruleID, kind string, amount decimalx.Decimal, state, reverses string) *models.CommissionLine {
	line := src
	line.BaseModel = src.BaseModel
	line.ID = repository.NewID()
	line.ConversionID = conv.ID
	line.RuleID = ruleID
	line.Kind = kind
	line.Amount = amount
	line.State = state
	line.StateChangedAt = e.now()
	line.ReversesLineID = reverses
	line.PayoutItemID = ""
	line.LedgerTxID = ""
	line.OpenFraudFlags = 0
	line.Version = 0
	line.CreatedAt = time.Time{}
	line.ModifiedAt = time.Time{}
	return &line
}

func (e *Engine) noteChargeback(ctx context.Context, attr *models.Attribution, ev Event) error {
	aff, err := e.Store.Affiliate(ctx, attr.AffiliateID)
	if err != nil {
		return err
	}
	since := e.now().AddDate(0, 0, -90)
	mon, err := e.Store.MonetaryCount(ctx, aff.ID, since)
	if err != nil {
		return err
	}
	rev, err := e.Store.ReversalCount(ctx, aff.ID, since)
	if err != nil {
		return err
	}
	rate := 0.0
	if mon > 0 {
		rate = float64(rev) / float64(mon)
	}
	cb, _ := e.Store.ChargebackCount(ctx, aff.ID)
	if rate > e.Fraud.refundRate() || (aff.Tier == models.TierT0 && cb > 0) {
		if err = e.Store.SetFraudHold(ctx, aff.ID, true); err != nil {
			return err
		}
		d := Decision{Rule: "F9", Outcome: models.OutcomeHold, Delta: 25,
			Reason: "Refunds or chargebacks on this partner need a review", Category: "refunds"}
		_ = e.saveDecision(ctx, ev.TenantID, ev.PartitionID, "affiliate", aff.ID, d)
		e.publish(ctx, "affiliate.fraud.decision", map[string]string{"rule": "F9", "affiliate_id": aff.ID})
	}
	return nil
}
