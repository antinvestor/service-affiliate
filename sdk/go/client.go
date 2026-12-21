// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Package affiliate is the few-line client product backends use.
// The product reports facts. It does not compute commission.
package affiliate

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	affiliatev1 "github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1"
	"github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1/affiliatev1connect"
)

// Config points the client at one program.
type Config struct {
	BaseURL   string
	Program   string
	Partition string
	Tenant    string
	HTTP      *http.Client
}

// Client calls TrackingService and AffiliateService.
type Client struct {
	cfg      Config
	tracking affiliatev1connect.TrackingServiceClient
	self     affiliatev1connect.AffiliateServiceClient
}

// New builds a client. The HTTP client should already carry its timeout.
func New(cfg Config) *Client {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	conn := connect.NewClient(connecthttp.NewTransport(cfg.HTTP, cfg.BaseURL))
	return &Client{
		cfg:      cfg,
		tracking: affiliatev1connect.NewTrackingServiceClient(conn),
		self:     affiliatev1connect.NewAffiliateServiceClient(conn),
	}
}

// Attach freezes attribution for a profile. Idempotent per program and profile.
type Attach struct {
	ProfileID string
	ClickID   string
	Coupon    string
	DeviceID  string
	Country   string
}

// AttachProfile records the signup or first login.
func (c *Client) AttachProfile(ctx context.Context, in Attach) error {
	_, err := c.tracking.AttachProfile(ctx, &affiliatev1.AttachProfileRequest{
		ProgramKey: c.cfg.Program, PartitionId: c.cfg.Partition, TenantId: c.cfg.Tenant,
		ProfileId: in.ProfileID, ClickId: in.ClickID, Coupon: in.Coupon,
		DeviceId: in.DeviceID, Country: in.Country,
	})
	return err
}

// Ref is a pointer at evidence in another system. Payloads are not copied.
type Ref struct {
	System string
	Ref    string
}

// Conversion is a quality or monetary fact. The service decides the commission.
type Conversion struct {
	Key       string
	Type      string
	ProfileID string
	At        time.Time
	Evidence  []Ref
}

// RecordConversion reports a fact. The idempotency key makes retries safe.
func (c *Client) RecordConversion(ctx context.Context, in Conversion) error {
	refs := make([]*affiliatev1.EvidenceRef, 0, len(in.Evidence))
	for _, ref := range in.Evidence {
		refs = append(refs, &affiliatev1.EvidenceRef{System: ref.System, Ref: ref.Ref})
	}
	when := in.At
	if when.IsZero() {
		when = time.Now().UTC()
	}
	_, err := c.tracking.RecordConversion(ctx, &affiliatev1.RecordConversionRequest{
		Event: &affiliatev1.ConversionEvent{
			IdempotencyKey: in.Key, Source: c.cfg.Program, Product: c.cfg.Program,
			PartitionId: c.cfg.Partition, TenantId: c.cfg.Tenant, SubjectProfileId: in.ProfileID,
			ConversionType: in.Type, Kind: affiliatev1.ConversionKind_QUALITY,
			OccurredAt: timestamppb.New(when), Evidence: refs,
		},
	})
	return err
}

// CreateLink mints a tracking link for the signed-in affiliate.
func (c *Client) CreateLink(ctx context.Context, destination, campaign string) (code, url string, err error) {
	resp, err := c.self.CreateLink(ctx, &affiliatev1.CreateLinkRequest{
		ProgramKey: c.cfg.Program, Destination: destination, Campaign: campaign,
	})
	if err != nil {
		return "", "", err
	}
	return resp.GetCode(), resp.GetUrl(), nil
}
