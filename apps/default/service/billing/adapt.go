// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Adapter decodes billing fan-out payloads into the canonical conversion
// envelope. It accepts the InvoicePaid JSON on service-payment main today
// and the optional profile, subscription, plan and route fields a separate
// change is adding. Credit-note and subscription lifecycle messages use the
// shapes billing already stores, so either the current or the enriched
// event decodes.
package billing

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/business"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
)

// InvoicePaid is billing.invoice.paid as published by service-payment
// apps/billing (EventNameInvoicePaid). Amount includes tax. Outcome
// "layaway_fee" is not a sale.
type InvoicePaid struct {
	InvoiceID     string           `json:"invoice_id"`
	InvoiceNumber string           `json:"invoice_number,omitempty"`
	SourceType    string           `json:"source_type,omitempty"`
	SourceRef     string           `json:"source_ref,omitempty"`
	Currency      string           `json:"currency"`
	Amount        decimalx.Decimal `json:"amount"`
	Tax           decimalx.Decimal `json:"tax"`
	TransactedAt  time.Time        `json:"transacted_at"`
	TenantID      string           `json:"tenant_id,omitempty"`
	PartitionID   string           `json:"partition_id,omitempty"`
	AccessID      string           `json:"access_id,omitempty"`
	Outcome       string           `json:"outcome,omitempty"`
	PlanKind      string           `json:"plan_kind,omitempty"`
	// Optional enrichment. Absent on main until the billing fan-out change lands.
	ProfileID             string `json:"profile_id,omitempty"`
	SubscriptionID        string `json:"subscription_id,omitempty"`
	PlanID                string `json:"plan_id,omitempty"`
	PaymentRoute          string `json:"payment_route,omitempty"`
	Country               string `json:"country,omitempty"`
	InstrumentFingerprint string `json:"instrument_fingerprint,omitempty"`
}

// CreditNoteIssued is the refund/chargeback fan-out. Field names follow the
// billing CreditNote model so a payload shaped like the row still decodes.
type CreditNoteIssued struct {
	ID             string           `json:"id,omitempty"`
	CreditNoteID   string           `json:"credit_note_id,omitempty"`
	InvoiceID      string           `json:"invoice_id"`
	Reason         string           `json:"reason"`
	Currency       string           `json:"currency"`
	Amount         decimalx.Decimal `json:"amount"`
	Tax            decimalx.Decimal `json:"tax_amount"`
	IssuedAt       time.Time        `json:"issued_at"`
	ProfileID      string           `json:"profile_id,omitempty"`
	PartitionID    string           `json:"partition_id,omitempty"`
	TenantID       string           `json:"tenant_id,omitempty"`
	SubscriptionID string           `json:"subscription_id,omitempty"`
}

// Lifecycle is subscription.lifecycle as published by billing today.
type Lifecycle struct {
	Event          string    `json:"event"`
	SubscriptionID string    `json:"subscription_id"`
	ProfileID      string    `json:"profile_id"`
	PlanID         string    `json:"plan_id"`
	State          string    `json:"state"`
	Currency       string    `json:"currency"`
	InvoiceID      string    `json:"invoice_id,omitempty"`
	PartitionID    string    `json:"partition_id,omitempty"`
	TenantID       string    `json:"tenant_id,omitempty"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// DecodeInvoicePaid maps a paid invoice. ok is false for layaway fees and empty payloads.
func DecodeInvoicePaid(msg []byte, productForSource func(string) string) (business.Event, bool, error) {
	var p InvoicePaid
	if err := json.Unmarshal(msg, &p); err != nil {
		return business.Event{}, false, fmt.Errorf("decode invoice paid: %w", err)
	}
	if p.InvoiceID == "" {
		return business.Event{}, false, fmt.Errorf("decode invoice paid: invoice_id is required")
	}
	if p.Outcome != "" && p.Outcome != "paid" {
		return business.Event{}, false, nil
	}
	net := p.Amount
	if p.Tax.IsPositive() && p.Amount.GreaterThan(p.Tax) {
		net = money.RoundHalfEven(p.Amount.Sub(p.Tax), p.Currency)
	}
	product := p.SourceType
	if productForSource != nil && productForSource(p.SourceType) != "" {
		product = productForSource(p.SourceType)
	}
	return business.Event{
		IdempotencyKey:   "billing:invoice:" + p.InvoiceID + ":paid",
		Source:           "billing",
		Product:          product,
		ProgramKey:       "",
		PartitionID:      p.PartitionID,
		TenantID:         p.TenantID,
		SubjectProfileID: p.ProfileID,
		ConversionType:   "payment.succeeded",
		Kind:             "MONETARY",
		Amount:           net,
		Tax:              p.Tax,
		Currency:         p.Currency,
		OccurredAt:       p.TransactedAt,
		SubscriptionID:   p.SubscriptionID,
		BillingPlan:      p.PlanID,
		PaymentRoute:     p.PaymentRoute,
		Country:          p.Country,
		Instrument:       p.InstrumentFingerprint,
		Evidence:         []business.Ref{{System: "billing.invoice", Ref: p.InvoiceID}},
	}, true, nil
}

// DecodeCreditNote maps a refund or chargeback onto a REVERSAL conversion.
func DecodeCreditNote(msg []byte) (business.Event, error) {
	var p CreditNoteIssued
	if err := json.Unmarshal(msg, &p); err != nil {
		return business.Event{}, fmt.Errorf("decode credit note: %w", err)
	}
	id := p.CreditNoteID
	if id == "" {
		id = p.ID
	}
	if id == "" || p.InvoiceID == "" {
		return business.Event{}, fmt.Errorf("decode credit note: id and invoice_id are required")
	}
	reason := strings.ToUpper(p.Reason)
	switch reason {
	case "REFUND", "CHARGEBACK", "CANCEL", "FRAUD":
	case "CANCELLATION":
		reason = "CANCEL"
	default:
		reason = "REFUND"
	}
	when := p.IssuedAt
	if when.IsZero() {
		when = time.Now().UTC()
	}
	return business.Event{
		IdempotencyKey:   "billing:credit_note:" + id,
		Source:           "billing",
		PartitionID:      p.PartitionID,
		TenantID:         p.TenantID,
		SubjectProfileID: p.ProfileID,
		ConversionType:   "payment.succeeded",
		Kind:             "REVERSAL",
		Amount:           p.Amount,
		Tax:              p.Tax,
		Currency:         p.Currency,
		OccurredAt:       when,
		SubscriptionID:   p.SubscriptionID,
		ReversesKey:      "billing:invoice:" + p.InvoiceID + ":paid",
		ReversalReason:   reason,
		Evidence:         []business.Ref{{System: "billing.credit_note", Ref: id}},
	}, nil
}

// DecodeLifecycle maps subscription.activated to a quality signal and
// subscription.cancelled to a watch update. Other events are ignored (ok false).
func DecodeLifecycle(msg []byte) (event string, watch business.Event, quality business.Event, ok bool, err error) {
	var p Lifecycle
	if err = json.Unmarshal(msg, &p); err != nil {
		return "", business.Event{}, business.Event{}, false, fmt.Errorf("decode subscription lifecycle: %w", err)
	}
	if p.SubscriptionID == "" {
		return "", business.Event{}, business.Event{}, false, fmt.Errorf("decode subscription lifecycle: subscription_id is required")
	}
	when := p.OccurredAt
	if when.IsZero() {
		when = time.Now().UTC()
	}
	base := business.Event{
		Source: "billing", PartitionID: p.PartitionID, TenantID: p.TenantID,
		SubjectProfileID: p.ProfileID, SubscriptionID: p.SubscriptionID,
		BillingPlan: p.PlanID, Currency: p.Currency, OccurredAt: when,
	}
	switch p.Event {
	case "subscription.activated":
		base.IdempotencyKey = "billing:subscription:" + p.SubscriptionID + ":activated"
		base.ConversionType = "subscription.activated"
		base.Kind = "QUALITY"
		return p.Event, base, base, true, nil
	case "subscription.cancelled":
		base.IdempotencyKey = "billing:subscription:" + p.SubscriptionID + ":cancelled"
		base.ConversionType = "subscription.cancelled"
		base.Kind = "QUALITY"
		return p.Event, base, business.Event{}, true, nil
	default:
		return p.Event, base, business.Event{}, false, nil
	}
}
