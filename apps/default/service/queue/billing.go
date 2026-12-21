// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package queue

import (
	"context"
	"fmt"

	"github.com/pitabwire/util"

	"github.com/antinvestor/service-affiliate/apps/default/service/billing"
	"github.com/antinvestor/service-affiliate/apps/default/service/business"
	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// Billing consumes the payment service's billing fan-out. The handler is the
// adapter: subjects and JSON stay at this edge, the engine only sees events.
type Billing struct {
	Engine *business.Engine
}

// Worker adapts a handler function to frame's queue.SubscribeWorker.
type Worker struct {
	Fn func(context.Context, map[string]string, []byte) error
}

func (w Worker) Handle(ctx context.Context, headers map[string]string, msg []byte) error {
	return w.Fn(ctx, headers, msg)
}

func (b *Billing) InvoicePaid(ctx context.Context, _ map[string]string, msg []byte) error {
	ev, ok, err := billing.DecodeInvoicePaid(msg, nil)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if _, err = b.Engine.Accept(ctx, ev); err != nil {
		return fmt.Errorf("invoice paid: %w", err)
	}
	return nil
}

func (b *Billing) CreditNote(ctx context.Context, _ map[string]string, msg []byte) error {
	ev, err := billing.DecodeCreditNote(msg)
	if err != nil {
		return err
	}
	if _, err = b.Engine.Accept(ctx, ev); err != nil {
		return fmt.Errorf("credit note: %w", err)
	}
	return nil
}

func (b *Billing) Lifecycle(ctx context.Context, _ map[string]string, msg []byte) error {
	name, watch, quality, ok, err := billing.DecodeLifecycle(msg)
	if err != nil {
		return err
	}
	if watch.SubscriptionID != "" {
		row := &models.SubscriptionWatch{
			SubscriptionID: watch.SubscriptionID, ProfileID: watch.SubjectProfileID,
			PlanID: watch.BillingPlan, State: name, LastEvent: name,
			Cancelled: name == "subscription.cancelled",
		}
		row.ID = repository.NewID()
		row.TenantID = watch.TenantID
		row.PartitionID = watch.PartitionID
		if uErr := b.Engine.Store.UpsertWatch(ctx, row); uErr != nil {
			util.Log(ctx).WithError(uErr).Info("subscription watch not stored")
		}
	}
	if !ok || quality.Kind == "" {
		return nil
	}
	if _, err = b.Engine.Accept(ctx, quality); err != nil {
		return fmt.Errorf("subscription lifecycle: %w", err)
	}
	return nil
}
