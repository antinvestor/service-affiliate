// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
)

func (s *EngineSuite) TestSelfReferral_IsRejected() {
	part := "part-f1"
	s.loadProgram(part)
	aff, _, err := s.engine.Enroll(s.ctx, "stawicv", part, "ten", "same-person", models.KindIndividual, "sam", "", "UG", "")
	require.NoError(s.T(), err)
	link, err := s.engine.CreateLink(s.ctx, aff, mustProgram(s, part), "https://stawicv.com/x", "", "")
	require.NoError(s.T(), err)
	touch, err := s.engine.RecordTouch(s.ctx, TouchIn{Code: link.Code, IP: "1.2.3.4", UserAgent: "Mozilla/5.0"})
	require.NoError(s.T(), err)
	_, err = s.engine.RecordTouch(s.ctx, TouchIn{ClickID: touch.ClickID, Beacon: true})
	require.NoError(s.T(), err)
	s.clock = s.clock.Add(time.Hour)
	out, err := s.engine.AttachProfile(s.ctx, AttachIn{
		ProgramKey: "stawicv", Partition: part, Tenant: "ten", ProfileID: "same-person", ClickID: touch.ClickID,
	})
	require.NoError(s.T(), err)
	require.False(s.T(), out.Credited)
	require.Equal(s.T(), models.AttrVoided, out.State)
}

func (s *EngineSuite) TestAccept_IsIdempotent() {
	part := "part-idem"
	s.loadProgram(part)
	s.credit(part, "aff-idem", "buyer-idem")
	ev := Event{
		IdempotencyKey: "billing:invoice:once:paid", Source: "billing", Product: "stawicv-pro-review",
		ProgramKey: "stawicv", PartitionID: part, TenantID: "ten", SubjectProfileID: "buyer-idem",
		ConversionType: "payment.succeeded", Kind: "MONETARY", Amount: money.Must("50000"),
		Currency: "UGX", OccurredAt: s.clock, PaymentRoute: "mobile_money",
	}
	first, err := s.engine.Accept(s.ctx, ev)
	require.NoError(s.T(), err)
	second, err := s.engine.Accept(s.ctx, ev)
	require.NoError(s.T(), err)
	require.True(s.T(), second.Duplicate)
	require.Equal(s.T(), first.ConversionID, second.ConversionID)
	require.Equal(s.T(), 1, second.Lines)
}

func (s *EngineSuite) TestDefaultHold_IsSevenDaysForMobileMoney() {
	part := "part-hold"
	raw := []byte(`
program: plain
billing_discount: false
destination_hosts: [stawicv.com]
attribution: {model: last_click, touch_window_days: 30}
conversion_types:
  - {key: payment.succeeded, kind: MONETARY}
plans:
  - key: simple
    version: 1
    applies_to: {product: plain-product}
    rules:
      - id: r1
        on: payment.succeeded
        pay: {percent: "10"}
`)
	_, _, err := s.engine.SaveProgram(s.ctx, raw, part, "ten")
	require.NoError(s.T(), err)
	aff, _, err := s.engine.Enroll(s.ctx, "plain", part, "ten", "aff-hold", models.KindIndividual, "h", "", "", "")
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.engine.Store.SetTier(s.ctx, aff.ID, models.TierT1, 0))
	aff, _ = s.engine.Store.Affiliate(s.ctx, aff.ID)
	link, err := s.engine.CreateLink(s.ctx, aff, mustProgramKey(s, part, "plain"), "https://stawicv.com/p", "", "")
	require.NoError(s.T(), err)
	touch, err := s.engine.RecordTouch(s.ctx, TouchIn{Code: link.Code, IP: "8.8.8.8", UserAgent: "Mozilla/5.0"})
	require.NoError(s.T(), err)
	_, err = s.engine.RecordTouch(s.ctx, TouchIn{ClickID: touch.ClickID, Beacon: true})
	require.NoError(s.T(), err)
	s.clock = s.clock.Add(time.Hour)
	_, err = s.engine.AttachProfile(s.ctx, AttachIn{
		ProgramKey: "plain", Partition: part, Tenant: "ten", ProfileID: "buyer-hold", ClickID: touch.ClickID,
	})
	require.NoError(s.T(), err)
	res, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "k1", Product: "plain-product", ProgramKey: "plain", PartitionID: part, TenantID: "ten",
		SubjectProfileID: "buyer-hold", ConversionType: "payment.succeeded", Kind: "MONETARY",
		Amount: money.Must("100"), Currency: "USD", OccurredAt: s.clock, PaymentRoute: "mobile_money",
	})
	require.NoError(s.T(), err)
	lines, err := s.engine.Store.LinesByConversion(s.ctx, res.ConversionID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), s.clock.Add(7*24*time.Hour).UTC(), lines[0].HoldUntil.UTC())
}

func (s *EngineSuite) TestEvidenceChain_VerifiesAndDetectsATamper() {
	part := "part-chain"
	s.loadProgram(part)
	s.credit(part, "aff-chain", "buyer-chain")
	_, err := s.engine.Accept(s.ctx, Event{
		IdempotencyKey: "chain-1", Product: "stawicv-pro-review", ProgramKey: "stawicv",
		PartitionID: part, TenantID: "ten", SubjectProfileID: "buyer-chain",
		ConversionType: "payment.succeeded", Kind: "MONETARY", Amount: money.Must("50000"),
		Currency: "UGX", OccurredAt: s.clock, PaymentRoute: "bank",
	})
	require.NoError(s.T(), err)
	aff, err := s.engine.Store.AffiliateByProfile(s.ctx, part, "aff-chain")
	require.NoError(s.T(), err)
	ok, n, head, mismatch, err := s.engine.VerifyChain(s.ctx, aff.ID)
	require.NoError(s.T(), err)
	require.True(s.T(), ok)
	require.GreaterOrEqual(s.T(), n, 2)
	require.NotEmpty(s.T(), head)
	require.Empty(s.T(), mismatch)

	_, err = s.engine.Store.RowsForTest(s.ctx, "UPDATE evidence_events SET hash = 'dead' WHERE affiliate_id = ? AND seq = 1", aff.ID)
	require.NoError(s.T(), err)
	ok, _, _, mismatch, err = s.engine.VerifyChain(s.ctx, aff.ID)
	require.NoError(s.T(), err)
	require.False(s.T(), ok)
	require.NotEmpty(s.T(), mismatch)
}

func (s *EngineSuite) TestJobRun_HonoursCancellation() {
	ctx, cancel := context.WithCancel(s.ctx)
	cancel()
	_, err := s.engine.RunJob(ctx, "HOLD_RELEASE", 10)
	require.Error(s.T(), err)
}

func (s *EngineSuite) credit(part, affiliateProfile, buyer string) {
	s.T().Helper()
	aff, _, err := s.engine.Enroll(s.ctx, "stawicv", part, "ten", affiliateProfile, models.KindIndividual, "a", "", "UG", "")
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.engine.Store.SetTier(s.ctx, aff.ID, models.TierT1, 0))
	aff, _ = s.engine.Store.Affiliate(s.ctx, aff.ID)
	link, err := s.engine.CreateLink(s.ctx, aff, mustProgram(s, part), "https://stawicv.com/c", "", "")
	require.NoError(s.T(), err)
	touch, err := s.engine.RecordTouch(s.ctx, TouchIn{Code: link.Code, IP: "9.9.9.9", UserAgent: "Mozilla/5.0"})
	require.NoError(s.T(), err)
	_, err = s.engine.RecordTouch(s.ctx, TouchIn{ClickID: touch.ClickID, Beacon: true})
	require.NoError(s.T(), err)
	s.clock = s.clock.Add(time.Hour)
	out, err := s.engine.AttachProfile(s.ctx, AttachIn{
		ProgramKey: "stawicv", Partition: part, Tenant: "ten", ProfileID: buyer, ClickID: touch.ClickID,
	})
	require.NoError(s.T(), err)
	require.True(s.T(), out.Credited)
}

func mustProgramKey(s *EngineSuite, partition, key string) *models.Program {
	p, err := s.engine.Store.ProgramByKey(s.ctx, partition, key)
	require.NoError(s.T(), err)
	return p
}
