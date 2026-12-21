// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package peers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	bsrcommon "buf.build/gen/go/antinvestor/common/protocolbuffers/go/common/v1"
	ledgerv1connect "buf.build/gen/go/antinvestor/ledger/connectrpc/go/v2/v1/ledgerv1connect"
	ledgerv1 "buf.build/gen/go/antinvestor/ledger/protocolbuffers/go/v1"
	paymentv1connect "buf.build/gen/go/antinvestor/payment/connectrpc/go/v2/v1/paymentv1connect"
	paymentv1 "buf.build/gen/go/antinvestor/payment/protocolbuffers/go/v1"
	profilev1connect "buf.build/gen/go/antinvestor/profile/connectrpc/go/v2/profile/v1/profilev1connect"
	profilev1 "buf.build/gen/go/antinvestor/profile/protocolbuffers/go/profile/v1"
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/antinvestor/service-affiliate/apps/default/service/business"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
)

// Connect bundles the outbound clients. Empty URLs leave that client nil.
type Connect struct {
	HTTP       *http.Client
	LedgerURL  string
	PaymentURL string
	ProfileURL string
}

func transport(httpClient *http.Client, base string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(httpClient, strings.TrimRight(base, "/")))
}

// Ledger posts balanced pairs. A repeated transaction id is success.
type Ledger struct {
	api ledgerv1connect.LedgerServiceClient
}

func (c Connect) Ledger() business.Ledger {
	if c.LedgerURL == "" || c.HTTP == nil {
		return nil
	}
	return &Ledger{api: ledgerv1connect.NewLedgerServiceClient(transport(c.HTTP, c.LedgerURL))}
}

func (l *Ledger) Post(ctx context.Context, id, currency, debitAccount, creditAccount, amount string) error {
	amt := bsrMoney(money.Must(amount), currency)
	_, err := l.api.CreateTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Id: id, Currency: currency, Cleared: true,
		Entries: []*ledgerv1.TransactionEntry{
			{Id: fit(id + "-d"), AccountId: debitAccount, Amount: amt, Credit: false},
			{Id: fit(id + "-c"), AccountId: creditAccount, Amount: amt, Credit: true},
		},
	})
	return ignoreExists(err)
}

// Payer sends payouts through payment.v1.PaymentService/Send.
type Payer struct {
	api paymentv1connect.PaymentServiceClient
}

func (c Connect) Payer() business.Payer {
	if c.PaymentURL == "" || c.HTTP == nil {
		return nil
	}
	return &Payer{api: paymentv1connect.NewPaymentServiceClient(transport(c.HTTP, c.PaymentURL))}
}

func (p *Payer) Send(ctx context.Context, in business.PayoutSend) (string, error) {
	resp, err := p.api.Send(ctx, &paymentv1.SendRequest{Data: &paymentv1.Payment{
		ReferenceId: in.ReferenceID,
		BatchId:     in.BatchID,
		Route:       in.Route,
		Outbound:    true,
		Amount:      bsrMoney(money.Must(in.Amount), in.Currency),
		Recipient:   &bsrcommon.ContactLink{ProfileName: in.RecipientName},
	}})
	if err != nil {
		return "", err
	}
	if resp.GetData() == nil {
		return in.ReferenceID, nil
	}
	return resp.GetData().GetId(), nil
}

func (p *Payer) Status(ctx context.Context, paymentID string) (string, string, error) {
	resp, err := p.api.Status(ctx, &bsrcommon.StatusRequest{Id: paymentID})
	if err != nil {
		return "", "", err
	}
	return resp.GetState().String(), resp.GetExternalId(), nil
}

// Profiles reads KYC from the profile's verification_status property.
type Profiles struct {
	api profilev1connect.ProfileServiceClient
}

func (c Connect) Profiles() business.Profiles {
	if c.ProfileURL == "" || c.HTTP == nil {
		return nil
	}
	return &Profiles{api: profilev1connect.NewProfileServiceClient(transport(c.HTTP, c.ProfileURL))}
}

func (p *Profiles) KYC(ctx context.Context, profileID string) (string, string, error) {
	resp, err := p.api.GetById(ctx, &profilev1.GetByIdRequest{Id: profileID})
	if err != nil {
		return "", "", err
	}
	props := map[string]any{}
	if resp.GetData() != nil && resp.GetData().GetProperties() != nil {
		props = resp.GetData().GetProperties().AsMap()
	}
	status, _ := props["verification_status"].(string)
	if status == "" {
		status = "unverified"
	}
	name, _ := props["legal_name"].(string)
	return status, name, nil
}

func (p *Profiles) MergedWith(context.Context, string, string) (bool, error) { return false, nil }

func (p *Profiles) Session(context.Context, string) (string, string, string, error) {
	return "", "", "", nil
}

func ignoreExists(err error) error {
	if err == nil {
		return nil
	}
	var connectErr *connect.Error
	if errors.As(err, &connectErr) && connectErr.Code() == connect.CodeAlreadyExists {
		return nil
	}
	return err
}

func bsrMoney(amount interface{ String() string }, currency string) *bsrcommon.Money {
	m := money.Proto(money.Must(amount.String()), currency)
	if m.GetUnits() < 0 || m.GetNanos() < 0 {
		m.Units = -m.Units
		m.Nanos = -m.Nanos
	}
	return &bsrcommon.Money{CurrencyCode: m.GetCurrencyCode(), Units: m.GetUnits(), Nanos: m.GetNanos()}
}

func fit(id string) string {
	id = strings.ToLower(id)
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}
