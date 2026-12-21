// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package main

import (
	"context"
	"net/http"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/antinvestor/common/notification"
	affiliatev1 "github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1"
	"github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1/affiliatev1connect"
	"github.com/antinvestor/service-affiliate/apps/default/programs"
	"github.com/antinvestor/service-affiliate/apps/default/service/business"
	"github.com/antinvestor/service-affiliate/apps/default/service/handlers"
	"github.com/antinvestor/service-affiliate/apps/default/service/peers"
	"github.com/antinvestor/service-affiliate/apps/default/service/queue"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
	"github.com/antinvestor/service-affiliate/pkg/trustage"
	"github.com/pitabwire/frame/v3"
	fconfig "github.com/pitabwire/frame/v3/config"
	"github.com/pitabwire/frame/v3/datastore"
	"github.com/pitabwire/frame/v3/setup"
	"github.com/pitabwire/util"

	"github.com/antinvestor/service-affiliate/apps/default/config"
	"github.com/antinvestor/service-affiliate/apps/default/service/models"
)

func main() {
	tmpCtx := context.Background()
	cfg, err := fconfig.LoadWithOIDC[config.AffiliateConfig](tmpCtx)
	if err != nil {
		util.Log(tmpCtx).WithError(err).Fatal("could not load config")
		return
	}
	if cfg.Name() == "" {
		cfg.ServiceName = "service_affiliate"
	}

	ctx, svc := frame.NewServiceWithContext(tmpCtx, frame.WithConfig(&cfg), frame.WithDatastore())
	defer svc.Stop(ctx)
	log := util.Log(ctx)
	mgr := svc.DatastoreManager()

	svc.Setup().RegisterFunc(setup.NameMigrate, func(ctx context.Context) error {
		pool := mgr.GetPool(ctx, datastore.DefaultMigrationPoolName)
		if pool == nil {
			pool = mgr.GetPool(ctx, datastore.DefaultPoolName)
		}
		return mgr.Migrate(ctx, pool, cfg.GetDatabaseMigrationPath(), models.All()...)
	})
	svc.Setup().RegisterFunc(trustage.StepName, func(ctx context.Context) error {
		return trustage.SyncWorkflows(ctx, &cfg, "service-affiliate", false)
	})
	svc.Setup().RegisterFunc("programs", func(ctx context.Context) error {
		return syncPrograms(ctx, repository.NewStore(mgr.GetPool(ctx, datastore.DefaultPoolName)), &cfg)
	})
	reg := notification.NewRegistry("service_affiliate")
	reg.MustAdd(
		notification.New("template.affiliate.payout.paid", "Affiliate payout sent",
			"Your affiliate payout was sent.", "Your affiliate payout {{.amount}} {{.currency}} was sent.", "amount", "currency"),
		notification.New("template.affiliate.payout.failed", "Affiliate payout failed",
			"Your affiliate payout failed. Update your payout method.", "Your affiliate payout failed. Update the payout method and we will retry.", "amount"),
		notification.New("template.affiliate.dispute.resolved", "Affiliate appeal resolved",
			"Your appeal was resolved.", "Your appeal {{.dispute_id}} was resolved: {{.resolution}}.", "dispute_id", "resolution"),
	)
	notification.RegisterTemplateSync(svc, &cfg, notification.Target{Endpoint: cfg.NotificationServiceURI}, reg)

	sd := affiliatev1.File_affiliate_v1_affiliate_proto.Services().ByName("AffiliateService")
	if frame.ShouldRunSetup(&cfg) {
		svc.Init(ctx, frame.WithPermissionRegistration(sd))
		if err = svc.RunSetupForProcess(ctx, &cfg); err != nil {
			log.WithError(err).Fatal("setup plan failed")
		}
		log.Info("setup plan complete")
		return
	}

	pool := mgr.GetPool(ctx, datastore.DefaultPoolName)
	engine := &business.Engine{
		Store:      repository.NewStore(pool),
		Holds:      business.Holds{Card: cfg.HoldCardDays, MobileMoney: cfg.HoldMobileMoneyDays, Bank: cfg.HoldBankDays, Bounty: cfg.HoldBountyDays},
		PublicBase: cfg.PublicBaseURL,
		HMACKey:    []byte(cfg.HMACKey),
	}
	clients := peers.Connect{HTTP: svc.HTTPClientManager().Client(ctx), LedgerURL: cfg.LedgerURL, PaymentURL: cfg.PaymentURL, ProfileURL: cfg.ProfileURL}
	engine.Ledger = clients.Ledger()
	engine.Payer = clients.Payer()
	engine.Profiles = clients.Profiles()

	server := &handlers.Server{Engine: engine}
	rpc := connect.NewServer()
	affiliatev1connect.RegisterTrackingServiceHandler(rpc, server)
	affiliatev1connect.RegisterAffiliateServiceHandler(rpc, server)
	affiliatev1connect.RegisterProgramAdminServiceHandler(rpc, server)
	affiliatev1connect.RegisterAffiliateJobServiceHandler(rpc, server)

	mux := http.NewServeMux()
	mux.Handle("/", (&handlers.Edge{Engine: engine}).Handler())
	connecthttp.Mount(mux, rpc)

	opts := []frame.Option{frame.WithHTTPHandler(mux)}
	consumer := &queue.Billing{Engine: engine}
	if cfg.InvoicePaidURI != "" {
		opts = append(opts, frame.WithRegisterSubscriber("billing-invoice-paid", cfg.InvoicePaidURI, queue.Worker{Fn: consumer.InvoicePaid}))
	}
	if cfg.CreditNoteURI != "" {
		opts = append(opts, frame.WithRegisterSubscriber("billing-credit-note", cfg.CreditNoteURI, queue.Worker{Fn: consumer.CreditNote}))
	}
	if cfg.SubscriptionURI != "" {
		opts = append(opts, frame.WithRegisterSubscriber("billing-subscription-lifecycle", cfg.SubscriptionURI, queue.Worker{Fn: consumer.Lifecycle}))
	}
	svc.Init(ctx, opts...)
	if err = svc.Run(ctx, ""); err != nil {
		log.WithError(err).Fatal("could not run server")
	}
}

func syncPrograms(ctx context.Context, store *repository.Store, cfg *config.AffiliateConfig) error {
	if store == nil {
		return nil
	}
	engine := &business.Engine{Store: store, Holds: business.Holds{Card: cfg.HoldCardDays, MobileMoney: cfg.HoldMobileMoneyDays, Bank: cfg.HoldBankDays, Bounty: cfg.HoldBountyDays}}
	entries, err := programs.FS.ReadDir(".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		raw, readErr := programs.FS.ReadFile(entry.Name())
		if readErr != nil {
			return readErr
		}
		if _, _, saveErr := engine.SaveProgram(ctx, raw, "", ""); saveErr != nil {
			util.Log(ctx).WithError(saveErr).WithField("program", entry.Name()).Info("embedded program not published; set a real partition to sync it")
		}
	}
	return nil
}
