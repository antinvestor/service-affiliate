// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"os"
	"testing"
	"time"

	"github.com/pitabwire/util/decimalx"
	"github.com/stretchr/testify/require"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
)

func (s *EngineSuite) TestWorkedExample_OneOffMobileMoney() {
	part := "part-cv"
	s.loadProgram(part)
	aff, _, err := s.engine.Enroll(s.ctx, "stawicv", part, "ten", "aff-profile", models.KindIndividual, "ada", "", "UG", "")
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.engine.Store.SetTier(s.ctx, aff.ID, models.TierT1, 0))
	aff, _ = s.engine.Store.Affiliate(s.ctx, aff.ID)
	require.Equal(s.T(), models.TierT1, aff.Tier)

	link, err := s.engine.CreateLink(s.ctx, aff, mustProgram(s, part), "https://stawicv.com/review", "pro", "")
	require.NoError(s.T(), err)
	touch, err := s.engine.RecordTouch(s.ctx, TouchIn{
		Code: link.Code, Partition: part, Tenant: "ten", IP: "102.1.2.3", UserAgent: "Mozilla/5.0",
	})
	require.NoError(s.T(), err)
	_, err = s.engine.RecordTouch(s.ctx, TouchIn{ClickID: touch.ClickID, Beacon: true})
	require.NoError(s.T(), err)
	s.clock = s.clock.Add(time.Hour)
	out, err := s.engine.AttachProfile(s.ctx, AttachIn{
		ProgramKey: "stawicv", Partition: part, Tenant: "ten", ProfileID: "buyer-1", ClickID: touch.ClickID, Country: "UG",
	})
	require.NoError(s.T(), err)
	require.True(s.T(), out.Credited, "click should be credited")

	res, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "billing:invoice:inv1:paid", Source: "billing", Product: "stawicv-pro-review",
		ProgramKey: "stawicv", PartitionID: part, TenantID: "ten", SubjectProfileID: "buyer-1",
		ConversionType: "payment.succeeded", Kind: "MONETARY",
		Amount: money.Must("50000"), Currency: "UGX", OccurredAt: s.clock,
		PaymentRoute: "mobile_money",
	})
	require.NoError(s.T(), err)
	require.Equal(s.T(), 1, res.Lines)
	lines, err := s.engine.Store.LinesByConversion(s.ctx, res.ConversionID)
	require.NoError(s.T(), err)
	sameMoney(s.T(), lines[0].Amount, "10000")
	require.Equal(s.T(), models.StateHeld, lines[0].State)
	require.Equal(s.T(), s.clock.Add(14*24*time.Hour), lines[0].HoldUntil.UTC())

	s.clock = s.clock.Add(15 * 24 * time.Hour)
	job, err := s.engine.ReleaseHolds(s.ctx, 50)
	require.NoError(s.T(), err)
	require.GreaterOrEqual(s.T(), job.Processed, 1)
	got, err := s.engine.Store.Line(s.ctx, lines[0].ID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), models.StatePayable, got.State)
	sameMoney(s.T(), got.Amount, "10000")
}

func (s *EngineSuite) TestWorkedExample_RecurringRefundAndChargeback() {
	part := "part-hire"
	s.loadProgram(part)
	aff, _, err := s.engine.Enroll(s.ctx, "stawicv", part, "ten", "aff-hire", models.KindBusiness, "ada ltd", "Ada Ltd", "UG", "TIN1")
	require.NoError(s.T(), err)
	require.Equal(s.T(), models.KindBusiness, aff.Kind)
	require.NoError(s.T(), s.engine.Store.SetTier(s.ctx, aff.ID, models.TierT1, 0))
	aff, _ = s.engine.Store.Affiliate(s.ctx, aff.ID)
	program := mustProgram(s, part)
	link, err := s.engine.CreateLink(s.ctx, aff, program, "https://stawicv.com/hire", "hire", "")
	require.NoError(s.T(), err)
	touch, err := s.engine.RecordTouch(s.ctx, TouchIn{Code: link.Code, IP: "41.1.2.3", UserAgent: "Mozilla/5.0", Country: "UG"})
	require.NoError(s.T(), err)
	_, err = s.engine.RecordTouch(s.ctx, TouchIn{ClickID: touch.ClickID, Beacon: true})
	require.NoError(s.T(), err)
	s.clock = s.clock.Add(time.Hour)
	day0 := s.clock
	attached, err := s.engine.AttachProfile(s.ctx, AttachIn{
		ProgramKey: "stawicv", Partition: part, Tenant: "ten", ProfileID: "buyer-hire", ClickID: touch.ClickID,
	})
	require.NoError(s.T(), err)
	require.True(s.T(), attached.Credited)

	pay := func(day time.Time, n int) string {
		s.clock = day
		res, aErr := s.engine.Accept(s.ctx, Event{
			IdempotencyKey: "billing:invoice:hire-" + string(rune('0'+n)) + ":paid",
			Source:         "billing", Product: "stawi-hire", ProgramKey: "stawicv",
			PartitionID: part, TenantID: "ten", SubjectProfileID: "buyer-hire",
			ConversionType: "payment.succeeded", Kind: "MONETARY",
			Amount: money.Must("49.00"), Currency: "USD", OccurredAt: day,
			PaymentRoute: "card", BillingPlan: "hire-growth", SubscriptionID: "sub-1",
		})
		require.NoError(s.T(), aErr)
		return res.ConversionID
	}
	c1 := pay(day0, 1)
	lines, err := s.engine.Store.LinesByConversion(s.ctx, c1)
	require.NoError(s.T(), err)
	require.Len(s.T(), lines, 1)
	sameMoney(s.T(), lines[0].Amount, "12.25")
	require.Equal(s.T(), models.StateHeld, lines[0].State)
	require.Contains(s.T(), lines[0].HoldReason, "gate:")
	require.Nil(s.T(), lines[0].HoldUntil)

	day3 := day0.Add(3 * 24 * time.Hour)
	s.clock = day3
	job, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "stawicv:job.first_posted:ws1", Source: "stawicv", Product: "stawi-hire",
		ProgramKey: "stawicv", PartitionID: part, TenantID: "ten", SubjectProfileID: "buyer-hire",
		ConversionType: "job.first_posted", Kind: "QUALITY", Currency: "USD", OccurredAt: day3,
	})
	require.NoError(s.T(), err)
	bountyLines, err := s.engine.Store.LinesByConversion(s.ctx, job.ConversionID)
	require.NoError(s.T(), err)
	require.Len(s.T(), bountyLines, 1)
	sameMoney(s.T(), bountyLines[0].Amount, "10")
	require.Equal(s.T(), day3.Add(14*24*time.Hour).UTC(), bountyLines[0].HoldUntil.UTC())

	cycle1, err := s.engine.Store.Line(s.ctx, lines[0].ID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), "card", cycle1.HoldReason)
	require.Equal(s.T(), day3.Add(60*24*time.Hour).UTC(), cycle1.HoldUntil.UTC())

	c2 := pay(day0.Add(30*24*time.Hour), 2)
	c3 := pay(day0.Add(60*24*time.Hour), 3)
	_ = c2
	s.clock = day3.Add(60 * 24 * time.Hour)
	_, err = s.engine.ReleaseHolds(s.ctx, 50)
	require.NoError(s.T(), err)
	cycle1, err = s.engine.Store.Line(s.ctx, lines[0].ID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), models.StatePayable, cycle1.State)

	s.clock = day0.Add(70 * 24 * time.Hour)
	rev, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "billing:credit_note:cn-3", Source: "billing", Product: "stawi-hire",
		ProgramKey: "stawicv", PartitionID: part, TenantID: "ten",
		Kind: "REVERSAL", ReversesKey: "billing:invoice:hire-" + string(rune('0'+3)) + ":paid",
		ReversalReason: "REFUND", Amount: money.Must("24.50"), Currency: "USD", OccurredAt: s.clock,
	})
	require.NoError(s.T(), err)
	require.GreaterOrEqual(s.T(), rev.Lines, 2)
	original3, err := s.engine.Store.LinesByConversion(s.ctx, c3)
	require.NoError(s.T(), err)
	var reversed bool
	for _, line := range original3 {
		if line.State == models.StateReversed && line.Amount.Equal(money.Must("12.25")) {
			reversed = true
		}
	}
	require.True(s.T(), reversed, "cycle 3 original is reversed")
	revLines, err := s.engine.Store.LinesByConversion(s.ctx, rev.ConversionID)
	require.NoError(s.T(), err)
	var sawNeg, sawRest bool
	for _, line := range revLines {
		if line.Amount.Equal(money.Must("-6.12")) {
			sawNeg = true
		}
		if line.Amount.Equal(money.Must("6.13")) && line.State == models.StateHeld {
			sawRest = true
		}
	}
	require.True(s.T(), sawNeg, "proportional reversal -6.12")
	require.True(s.T(), sawRest, "remainder 6.13 stays held")

	s.clock = day0.Add(95 * 24 * time.Hour)
	cb, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "billing:credit_note:cn-2", Source: "billing", Product: "stawi-hire",
		ProgramKey: "stawicv", PartitionID: part, TenantID: "ten",
		Kind: "REVERSAL", ReversesKey: "billing:invoice:hire-2:paid",
		ReversalReason: "CHARGEBACK", Amount: money.Must("49.00"), Currency: "USD", OccurredAt: s.clock,
	})
	require.NoError(s.T(), err)
	cbLines, err := s.engine.Store.LinesByConversion(s.ctx, cb.ConversionID)
	require.NoError(s.T(), err)
	var sawCB bool
	for _, line := range cbLines {
		if line.Amount.Equal(money.Must("-12.25")) {
			sawCB = true
		}
	}
	require.True(s.T(), sawCB, "full chargeback reverses cycle 2")
	cycle2, err := s.engine.Store.LinesByConversion(s.ctx, c2)
	require.NoError(s.T(), err)
	require.Equal(s.T(), models.StateReversed, cycle2[0].State)
}

func sameMoney(t *testing.T, got decimalx.Decimal, want string) {
	t.Helper()
	require.True(t, got.Equal(money.Must(want)), "got %s want %s", got.String(), want)
}

func (s *EngineSuite) loadProgram(partition string) {
	raw, err := os.ReadFile("../../programs/stawicv.yaml")
	require.NoError(s.T(), err)
	_, _, err = s.engine.SaveProgram(s.ctx, raw, partition, "ten")
	require.NoError(s.T(), err)
}

func mustProgram(s *EngineSuite, partition string) *models.Program {
	p, err := s.engine.Store.ProgramByKey(s.ctx, partition, "stawicv")
	require.NoError(s.T(), err)
	return p
}
