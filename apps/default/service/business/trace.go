// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/plan"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// Trace is the affiliate-facing path for one commission. It hides the referred person.
type Trace struct {
	Line     models.CommissionLine
	Steps    []Step
	Rules    []models.FraudDecision
	PlanText string
	Version  string
}

// Step is one stage of the path.
type Step struct {
	Stage   string
	Summary string
	Ref     string
	State   string
}

// CommissionTrace loads the same rows the payout job uses.
func (e *Engine) CommissionTrace(ctx context.Context, affiliateID, lineID string) (Trace, error) {
	line, err := e.Store.Line(ctx, lineID)
	if err != nil {
		return Trace{}, err
	}
	if line.AffiliateID != affiliateID {
		return Trace{}, fmt.Errorf("commission is not on this account")
	}
	var steps []Step
	if line.AttributionID != "" {
		attr, aErr := e.Store.Attribution(ctx, line.AttributionID)
		if aErr == nil {
			steps = append(steps, Step{Stage: "attribution", Summary: attr.ReferralAlias + " " + attr.Model, State: attr.State, Ref: attr.ID})
			if attr.TouchID != "" {
				touch, tErr := e.Store.Touch(ctx, attr.TouchID)
				if tErr == nil {
					credit := "credited"
					if touch.IsBot || touch.Rejected {
						credit = "not credited"
						if touch.RejectRule != "" {
							credit += ": rule " + touch.RejectRule
						}
					}
					steps = append([]Step{{
						Stage: "touch", State: credit,
						Summary: touch.Country + " " + touch.UAClass + " " + touch.LandedAt.Format("2006-01-02 15"),
						Ref:     touch.ClickID,
					}}, steps...)
				}
			}
		}
	}
	conv, cErr := e.Store.Conversion(ctx, line.ConversionID)
	if cErr == nil {
		ref := ""
		if len(conv.EvidenceRefs) > 8 {
			ref = conv.EvidenceRefs
			if len(ref) > 24 {
				ref = ref[:24]
			}
		}
		steps = append(steps, Step{
			Stage: "conversion", State: conv.Kind,
			Summary: fmt.Sprintf("%s cycle %d base %s %s", line.ConversionType, line.CycleNo, line.BaseAmount.String(), line.Currency),
			Ref:     ref,
		})
	}
	steps = append(steps, Step{
		Stage: "commission", State: line.State,
		Summary: fmt.Sprintf("%s %s %s", line.Rate, line.Amount.String(), line.Currency),
		Ref:     line.ID,
	})
	revs, _ := e.Store.LinesReversing(ctx, line.ID)
	for _, rev := range revs {
		steps = append(steps, Step{Stage: "reversal", State: rev.State, Summary: rev.Amount.String() + " " + rev.Currency, Ref: rev.ID})
	}
	if line.PayoutItemID != "" {
		item, pErr := e.Store.PayoutItem(ctx, line.PayoutItemID)
		if pErr == nil {
			steps = append(steps, Step{Stage: "payout", State: item.State, Summary: "net " + item.Net.String(), Ref: last4(item.ProviderRef)})
		}
	}
	rules, _ := e.Store.FraudForSubject(ctx, line.ConversionID)
	text, version := "", ""
	if line.PlanVersionID != "" {
		pv, pErr := e.Store.PlanVersionByID(ctx, line.PlanVersionID)
		if pErr == nil {
			parsed, dErr := plan.DecodePlan(pv.RulesJSON)
			if dErr == nil {
				for _, rule := range parsed.Rules {
					if rule.ID == line.RuleID {
						text = rule.ID + " on " + rule.On
					}
				}
			}
			version = fmt.Sprintf("%s v%d", pv.PlanKey, pv.PlanVersion)
		}
	}
	return Trace{Line: *line, Steps: steps, Rules: rules, PlanText: text, Version: version}, nil
}

// Balance is one currency and product slice of an affiliate's single balance.
type Balance struct {
	Currency string
	Product  string
	Held     string
	Payable  string
	Paid     string
}

// Balances groups lines by currency and product.
func (e *Engine) Balances(ctx context.Context, affiliateID string) ([]Balance, error) {
	rows, err := e.Store.BalanceRows(ctx, affiliateID)
	if err != nil {
		return nil, err
	}
	type key struct{ c, p string }
	acc := map[key]*Balance{}
	var order []key
	for _, row := range rows {
		k := key{row.Currency, row.Product}
		b, ok := acc[k]
		if !ok {
			b = &Balance{Currency: row.Currency, Product: row.Product, Held: "0", Payable: "0", Paid: "0"}
			acc[k] = b
			order = append(order, k)
		}
		add := func(cur string) string {
			return money.RoundHalfEven(money.Must(cur).Add(row.Amount), row.Currency).String()
		}
		switch row.State {
		case models.StateHeld:
			b.Held = add(b.Held)
		case models.StatePayable, models.StateInPayout:
			b.Payable = add(b.Payable)
		case models.StatePaid:
			b.Paid = add(b.Paid)
		}
	}
	out := make([]Balance, 0, len(order))
	for _, k := range order {
		out = append(out, *acc[k])
	}
	return out, nil
}

// StatementCSV is the payout view plus the chain head.
func (e *Engine) StatementCSV(ctx context.Context, affiliateID, currency string) (string, string, error) {
	rows, err := e.Store.LinesForAffiliate(ctx, affiliateID, 200)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	b.WriteString("line,state,amount,currency,rule,hold_until,product\n")
	for _, row := range rows {
		if currency != "" && row.Currency != currency {
			continue
		}
		hold := ""
		if row.HoldUntil != nil {
			hold = row.HoldUntil.Format(time.RFC3339)
		}
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%s\n", row.ID, row.State, row.Amount.String(), row.Currency, row.RuleID, hold, row.Product)
	}
	head := ""
	if ev, hErr := e.Store.EvidenceHead(ctx, affiliateID); hErr == nil {
		head = ev.Hash
	}
	return b.String(), head, nil
}

// OpenDispute records an appeal against a line the affiliate owns.
func (e *Engine) OpenDispute(ctx context.Context, aff *models.Affiliate, subject, reason string) (*models.Dispute, error) {
	line, err := e.Store.Line(ctx, subject)
	if err != nil {
		return nil, err
	}
	if line.AffiliateID != aff.ID {
		return nil, fmt.Errorf("commission is not on this account")
	}
	row := &models.Dispute{AffiliateID: aff.ID, SubjectID: subject, Reason: reason, State: models.DisputeOpen}
	row.ID = repository.NewID()
	row.TenantID = aff.TenantID
	row.PartitionID = aff.PartitionID
	if err = e.Store.Insert(ctx, row); err != nil {
		return nil, err
	}
	e.publish(ctx, "affiliate.dispute.state_changed", map[string]string{"id": row.ID, "state": row.State})
	return row, nil
}
