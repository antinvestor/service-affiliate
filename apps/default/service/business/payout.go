// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"errors"
	"fmt"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

func (e *Engine) threshold(currency string) decimalx.Decimal {
	if e.Thresholds != nil {
		if v, ok := e.Thresholds[currency]; ok {
			return v
		}
	}
	switch currency {
	case "UGX":
		return money.Must("50000")
	case "KES":
		return money.Must("1500")
	default:
		return money.Must("20")
	}
}

// PayoutBatch claims payable lines into a weekly batch. KYC blocks payment, not earning.
func (e *Engine) PayoutBatch(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	if batch <= 0 {
		batch = 100
	}
	affs, err := e.Store.ActiveAffiliates(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	year, week := e.now().ISOWeek()
	period := fmt.Sprintf("%d-W%02d", year, week)
	n := 0
	for _, aff := range affs {
		if err = ctx.Err(); err != nil {
			return JobResult{Processed: n}, err
		}
		lines, lErr := e.Store.BalanceRows(ctx, aff.ID)
		if lErr != nil {
			return JobResult{}, lErr
		}
		byCur := map[string][]models.CommissionLine{}
		for _, line := range lines {
			if line.State == models.StatePayable {
				byCur[line.Currency] = append(byCur[line.Currency], line)
			}
		}
		for currency, group := range byCur {
			sum := decimalx.Zero()
			for _, line := range group {
				sum = sum.Add(line.Amount)
			}
			if sum.LessThan(e.threshold(currency)) || !sum.IsPositive() {
				continue
			}
			if aff.KYCState != models.KYCVerified {
				continue
			}
			item, created, cErr := e.ensurePayout(ctx, &aff, period, currency, sum)
			if cErr != nil {
				return JobResult{}, cErr
			}
			if !created && item.State != models.PayoutCreated && item.State != models.PayoutReview {
				continue
			}
			claimed := decimalx.Zero()
			for _, line := range group {
				won, clErr := e.Store.ClaimPayable(ctx, line.ID, item.ID, e.now())
				if clErr != nil {
					return JobResult{}, clErr
				}
				if won {
					claimed = claimed.Add(line.Amount)
				}
			}
			if !claimed.IsPositive() {
				continue
			}
			if err = e.finishPayout(ctx, &aff, item, claimed); err != nil {
				return JobResult{}, err
			}
			n++
		}
	}
	return JobResult{Processed: n, More: len(affs) == batch}, nil
}

func (e *Engine) ensurePayout(ctx context.Context, aff *models.Affiliate, period, currency string, gross decimalx.Decimal) (*models.PayoutItem, bool, error) {
	batch := &models.PayoutBatch{PeriodKey: period, Currency: currency, State: models.PayoutCreated, Total: gross}
	batch.ID = repository.NewID()
	batch.TenantID = aff.TenantID
	batch.PartitionID = aff.PartitionID
	err := e.Store.Insert(ctx, batch)
	if errors.Is(err, repository.ErrDuplicate) {
		// A later lookup is unnecessary for the item unique key: we still insert the item.
		err = nil
	}
	if err != nil {
		return nil, false, err
	}
	rate, _, rErr := e.Store.Withholding(ctx, aff.TaxResidency, "resident")
	if rErr != nil {
		return nil, false, rErr
	}
	withholding := decimalx.Zero()
	if rate != "" {
		withholding, err = money.Percent(gross, rate, currency)
		if err != nil {
			return nil, false, err
		}
	}
	state := models.PayoutCreated
	if aff.Tier == models.TierT0 {
		state = models.PayoutReview
	}
	item := &models.PayoutItem{
		BatchID: batch.ID, AffiliateID: aff.ID, Gross: gross, Withholding: withholding,
		Net: money.RoundHalfEven(gross.Sub(withholding), currency), Currency: currency,
		State: state, WithholdingRate: rate,
	}
	if aff.PayoutMethodID != "" {
		if method, mErr := e.Store.PayoutMethod(ctx, aff.PayoutMethodID); mErr == nil {
			item.Route = method.Route
		}
	}
	item.ID = repository.NewID()
	item.TenantID = aff.TenantID
	item.PartitionID = aff.PartitionID
	err = e.Store.Insert(ctx, item)
	if errors.Is(err, repository.ErrDuplicate) {
		return item, false, nil
	}
	return item, true, err
}

func (e *Engine) finishPayout(ctx context.Context, aff *models.Affiliate, item *models.PayoutItem, claimed decimalx.Decimal) error {
	if item.State == models.PayoutReview || e.Payer == nil {
		return e.appendEvidence(ctx, aff.TenantID, aff.PartitionID, aff.ID, "payout", item.ID, map[string]string{
			"state": item.State, "net": item.Net.String(),
		})
	}
	if e.Ledger != nil && item.Withholding.IsPositive() {
		id := ledgerRef("afw", item.ID)
		if err := e.Ledger.Post(ctx, id, item.Currency,
			ledgerRef("afp", aff.ID+item.Currency),
			ledgerRef("aft", aff.PartitionID+item.Currency),
			item.Withholding.String()); err != nil {
			return err
		}
	}
	methodName := aff.DisplayHandle
	account := ""
	if aff.PayoutMethodID != "" {
		if method, err := e.Store.PayoutMethod(ctx, aff.PayoutMethodID); err == nil {
			methodName = method.RecipientName
			account = method.AccountHash
			kycName := ""
			_, kycName, _ = e.profiles().KYC(ctx, aff.ProfileID)
			if kycName != "" && kycName != methodName {
				return nil
			}
		}
	}
	paymentID, err := e.Payer.Send(ctx, PayoutSend{
		ReferenceID: item.ID, BatchID: item.BatchID, Route: item.Route, Currency: item.Currency,
		Amount: claimed.String(), RecipientName: methodName, AccountHash: account,
	})
	if err != nil {
		return err
	}
	_, err = e.Store.SetPayoutState(ctx, item.ID, item.State, models.PayoutSubmitted, paymentID, "")
	return err
}

// PayoutReconcile reads payment status and moves lines to paid or back to payable.
func (e *Engine) PayoutReconcile(ctx context.Context, batch int) (JobResult, error) {
	if err := ctx.Err(); err != nil {
		return JobResult{}, err
	}
	if e.Payer == nil {
		return JobResult{}, nil
	}
	items, err := e.Store.SubmittedItems(ctx, batch)
	if err != nil {
		return JobResult{}, err
	}
	n := 0
	for _, item := range items {
		state, provider, sErr := e.Payer.Status(ctx, item.PaymentID)
		if sErr != nil {
			return JobResult{}, sErr
		}
		switch state {
		case "paid", "success":
			won, uErr := e.Store.SetPayoutState(ctx, item.ID, models.PayoutSubmitted, models.PayoutPaid, "", provider)
			if uErr != nil {
				return JobResult{}, uErr
			}
			if !won {
				continue
			}
			lines, lErr := e.Store.LinesInPayout(ctx, item.ID)
			if lErr != nil {
				return JobResult{}, lErr
			}
			for _, line := range lines {
				if line.Amount.IsNegative() {
					_, _ = e.Store.MarkPaid(ctx, line.ID, ledgerRef("afp", item.ID), e.now())
					continue
				}
				_, _ = e.Store.MarkPaid(ctx, line.ID, ledgerRef("afp", item.ID), e.now())
			}
			if e.Ledger != nil {
				id := ledgerRef("afp", item.ID)
				_ = e.Ledger.Post(ctx, id, item.Currency,
					ledgerRef("afp", item.AffiliateID+item.Currency),
					ledgerRef("afl", item.PartitionID+item.Currency),
					item.Net.String())
			}
		case "failed":
			_, _ = e.Store.SetPayoutState(ctx, item.ID, models.PayoutSubmitted, models.PayoutFailed, "", provider)
			lines, _ := e.Store.LinesInPayout(ctx, item.ID)
			for _, line := range lines {
				_, _ = e.Store.ReleaseClaim(ctx, line.ID, e.now())
			}
		default:
			continue
		}
		n++
	}
	return JobResult{Processed: n, More: len(items) == batch}, nil
}

// SavePayoutMethod stores a hashed account. The name must match KYC before a send.
func (e *Engine) SavePayoutMethod(ctx context.Context, aff *models.Affiliate, route, name, account, currency string) (*models.PayoutMethod, error) {
	if route == "" || name == "" || account == "" {
		return nil, fmt.Errorf("%w: route, name and account are required", repository.ErrInvalid)
	}
	row := &models.PayoutMethod{
		AffiliateID: aff.ID, Route: route, RecipientName: name,
		AccountHash: e.mac("acct", account), AccountLast4: last4(account), Currency: currency,
	}
	row.ID = repository.NewID()
	row.TenantID = aff.TenantID
	row.PartitionID = aff.PartitionID
	if err := e.Store.Insert(ctx, row); err != nil {
		return nil, err
	}
	_ = e.Store.UpdateKYC(ctx, aff.ID, aff.KYCState, aff.Tier)
	aff.PayoutMethodID = row.ID
	_ = e.Store.SetPayoutMethod(ctx, aff.ID, row.ID)
	return row, nil
}
