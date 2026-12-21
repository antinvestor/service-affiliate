// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package billing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDecodeInvoicePaid_CurrentMainAndEnrichment(t *testing.T) {
	when := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	current := []byte(`{
		"invoice_id":"inv1","source_type":"stawicv-pro-review","currency":"UGX",
		"amount":"59000","tax":"9000","transacted_at":"2026-06-01T09:00:00Z",
		"tenant_id":"ten","partition_id":"part","outcome":"paid"
	}`)
	ev, ok, err := DecodeInvoicePaid(current, nil)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "billing:invoice:inv1:paid", ev.IdempotencyKey)
	require.Equal(t, "50000", ev.Amount.String())
	require.Equal(t, "stawicv-pro-review", ev.Product)
	require.Empty(t, ev.SubjectProfileID)
	require.True(t, ev.OccurredAt.Equal(when))

	enriched := []byte(`{
		"invoice_id":"inv2","source_type":"subscription","currency":"USD",
		"amount":"49","tax":"0","transacted_at":"2026-06-01T09:00:00Z",
		"tenant_id":"ten","partition_id":"part","outcome":"paid",
		"profile_id":"buyer","subscription_id":"sub1","plan_id":"hire-growth",
		"payment_route":"card","country":"UG"
	}`)
	ev, ok, err = DecodeInvoicePaid(enriched, func(source string) string {
		if source == "subscription" {
			return "stawi-hire"
		}
		return ""
	})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "buyer", ev.SubjectProfileID)
	require.Equal(t, "sub1", ev.SubscriptionID)
	require.Equal(t, "hire-growth", ev.BillingPlan)
	require.Equal(t, "card", ev.PaymentRoute)
	require.Equal(t, "stawi-hire", ev.Product)

	fee := []byte(`{"invoice_id":"inv3","currency":"USD","amount":"5","tax":"0","outcome":"layaway_fee","transacted_at":"2026-06-01T09:00:00Z"}`)
	_, ok, err = DecodeInvoicePaid(fee, nil)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestDecodeCreditNoteAndLifecycle(t *testing.T) {
	ev, err := DecodeCreditNote([]byte(`{
		"credit_note_id":"cn1","invoice_id":"inv2","reason":"REFUND",
		"amount":"24.50","currency":"USD","issued_at":"2026-08-10T09:00:00Z",
		"partition_id":"part","tenant_id":"ten","profile_id":"buyer"
	}`))
	require.NoError(t, err)
	require.Equal(t, "billing:credit_note:cn1", ev.IdempotencyKey)
	require.Equal(t, "billing:invoice:inv2:paid", ev.ReversesKey)
	require.Equal(t, "REVERSAL", ev.Kind)
	require.Equal(t, "REFUND", ev.ReversalReason)

	// A payload shaped like the CreditNote row (id, not credit_note_id).
	ev, err = DecodeCreditNote([]byte(`{"id":"cn2","invoice_id":"inv2","reason":"CHARGEBACK","amount":"49","currency":"USD"}`))
	require.NoError(t, err)
	require.Equal(t, "CHARGEBACK", ev.ReversalReason)
	require.Equal(t, "billing:credit_note:cn2", ev.IdempotencyKey)

	name, _, quality, ok, err := DecodeLifecycle([]byte(`{
		"event":"subscription.activated","subscription_id":"sub1","profile_id":"buyer",
		"plan_id":"hire-growth","state":"active","currency":"USD",
		"partition_id":"part","tenant_id":"ten","occurred_at":"2026-06-01T09:00:00Z"
	}`))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "subscription.activated", name)
	require.Equal(t, "QUALITY", quality.Kind)

	name, watch, quality, ok, err := DecodeLifecycle([]byte(`{
		"event":"subscription.cancelled","subscription_id":"sub1","profile_id":"buyer",
		"partition_id":"part","occurred_at":"2026-07-01T09:00:00Z"
	}`))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "subscription.cancelled", name)
	require.Empty(t, quality.Kind)
	require.Equal(t, "sub1", watch.SubscriptionID)

	_, _, _, ok, err = DecodeLifecycle([]byte(`{"event":"subscription.billed","subscription_id":"sub1"}`))
	require.NoError(t, err)
	require.False(t, ok)
}
