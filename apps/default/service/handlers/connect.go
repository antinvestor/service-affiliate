// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package handlers

import (
	"context"
	"time"

	commonv1 "buf.build/gen/go/antinvestor/common/protocolbuffers/go/common/v1"
	"connectrpc.com/connect/v2"
	"github.com/pitabwire/frame/v3/security"
	"google.golang.org/protobuf/types/known/timestamppb"

	affiliatev1 "github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1"
	"github.com/antinvestor/service-affiliate/apps/default/gen/affiliate/v1/affiliatev1connect"
	"github.com/antinvestor/service-affiliate/apps/default/service/business"
	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/money"
)

// Server is the connect surface. Business rules stay in the engine.
type Server struct {
	affiliatev1connect.UnimplementedTrackingServiceHandler
	affiliatev1connect.UnimplementedAffiliateServiceHandler
	affiliatev1connect.UnimplementedProgramAdminServiceHandler
	affiliatev1connect.UnimplementedAffiliateJobServiceHandler
	Engine *business.Engine
}

func profileOf(ctx context.Context) string {
	claims := security.ClaimsFromContext(ctx)
	if claims == nil {
		return ""
	}
	if id := claims.GetProfileID(); id != "" {
		return id
	}
	return claims.Subject
}

func (s *Server) affiliate(ctx context.Context, partition string) (*models.Affiliate, error) {
	profile := profileOf(ctx)
	if profile == "" {
		return nil, connect.NewError(connect.CodeUnauthenticated, "sign in required")
	}
	if partition == "" {
		if claims := security.ClaimsFromContext(ctx); claims != nil {
			partition = claims.GetPartitionID()
		}
	}
	row, err := s.Engine.Store.AffiliateByProfile(ctx, partition, profile)
	if err != nil {
		return nil, rpcErr(err)
	}
	return row, nil
}

func (s *Server) RecordTouch(ctx context.Context, req *affiliatev1.RecordTouchRequest) (*affiliatev1.RecordTouchResponse, error) {
	out, err := s.Engine.RecordTouch(ctx, business.TouchIn{
		ProgramKey: req.GetProgramKey(), Code: req.GetCode(), ClickID: req.GetClickId(),
		Beacon: req.GetBeacon(), LandingURL: req.GetLandingUrl(), Referrer: req.GetReferrer(),
		Country: req.GetCountry(), Partition: req.GetPartitionId(), Tenant: req.GetTenantId(),
		ProfileID: req.GetProfileId(),
	})
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.RecordTouchResponse{ClickId: out.ClickID, Attributable: out.Attributable, Bot: out.Bot, RejectedRule: out.RejectedRule}, nil
}

func (s *Server) AttachProfile(ctx context.Context, req *affiliatev1.AttachProfileRequest) (*affiliatev1.AttachProfileResponse, error) {
	out, err := s.Engine.AttachProfile(ctx, business.AttachIn{
		ProgramKey: req.GetProgramKey(), ProfileID: req.GetProfileId(), ClickID: req.GetClickId(),
		Coupon: req.GetCoupon(), Partition: req.GetPartitionId(), Tenant: req.GetTenantId(),
		DeviceID: req.GetDeviceId(), Country: req.GetCountry(), EmailDomain: req.GetEmailDomain(),
		EmailHash: req.GetEmailHash(), PhoneHash: req.GetPhoneHash(),
	})
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.AttachProfileResponse{
		AttributionId: out.AttributionID, State: out.State, Model: out.Model,
		AffiliateId: out.AffiliateID, Credited: out.Credited,
	}, nil
}

func (s *Server) RecordConversion(ctx context.Context, req *affiliatev1.RecordConversionRequest) (*affiliatev1.RecordConversionResponse, error) {
	ev := req.GetEvent()
	if ev == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "event is required")
	}
	in := business.Event{
		IdempotencyKey: ev.GetIdempotencyKey(), Source: ev.GetSource(), Product: ev.GetProduct(),
		PartitionID: ev.GetPartitionId(), TenantID: ev.GetTenantId(), SubjectProfileID: ev.GetSubjectProfileId(),
		ConversionType: ev.GetConversionType(), Kind: ev.GetKind().String(),
		Amount: money.FromProto(ev.GetAmount()), Tax: money.FromProto(ev.GetTax()),
		Currency: ev.GetAmount().GetCurrencyCode(), SubscriptionID: ev.GetSubscriptionId(),
		ReversesKey: ev.GetReversesKey(), ReversalReason: ev.GetReversalReason().String(),
		Coupon: ev.GetCouponCode(), ClickID: ev.GetClickId(),
	}
	if ev.GetOccurredAt() != nil {
		in.OccurredAt = ev.GetOccurredAt().AsTime()
	}
	res, err := s.Engine.Accept(ctx, in)
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.RecordConversionResponse{ConversionId: res.ConversionID, Duplicate: res.Duplicate, LinesWritten: int32(res.Lines)}, nil
}

func (s *Server) ResolveCode(ctx context.Context, req *affiliatev1.ResolveCodeRequest) (*affiliatev1.ResolveCodeResponse, error) {
	code, program, err := s.Engine.ResolveCode(ctx, req.GetPartitionId(), req.GetCode())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.ResolveCodeResponse{
		AffiliateId: code.AffiliateID, Code: code.Code,
		BillingDiscountEnabled: program.BillingDiscountEnabled, BillingDiscountId: code.BillingDiscountID,
	}, nil
}

func (s *Server) GetAttribution(ctx context.Context, req *affiliatev1.GetAttributionRequest) (*affiliatev1.GetAttributionResponse, error) {
	program, err := s.Engine.Store.ProgramByKey(ctx, req.GetPartitionId(), req.GetProgramKey())
	if err != nil {
		return nil, rpcErr(err)
	}
	row, err := s.Engine.Store.ActiveAttribution(ctx, program.ID, req.GetProfileId())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.GetAttributionResponse{
		AttributionId: row.ID, AffiliateId: row.AffiliateID, State: row.State, Model: row.Model,
	}, nil
}

func (s *Server) Enroll(ctx context.Context, req *affiliatev1.EnrollRequest) (*affiliatev1.EnrollResponse, error) {
	profile := req.GetProfileId()
	if profile == "" {
		profile = profileOf(ctx)
	}
	aff, code, err := s.Engine.Enroll(ctx, req.GetProgramKey(), req.GetPartitionId(), req.GetTenantId(), profile,
		req.GetKind(), req.GetDisplayHandle(), req.GetOrganisationName(), req.GetTaxResidency(), req.GetTin())
	if err != nil {
		return nil, rpcErr(err)
	}
	codeValue := ""
	if code != nil {
		codeValue = code.Code
	}
	return &affiliatev1.EnrollResponse{AffiliateId: aff.ID, State: aff.State, Tier: aff.Tier, Code: codeValue}, nil
}

func (s *Server) GetMe(ctx context.Context, req *affiliatev1.GetMeRequest) (*affiliatev1.GetMeResponse, error) {
	partition := ""
	if claims := security.ClaimsFromContext(ctx); claims != nil {
		partition = claims.GetPartitionID()
	}
	if req.GetProgramKey() != "" && partition == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "partition is required")
	}
	aff, err := s.affiliate(ctx, partition)
	if err != nil {
		return nil, err
	}
	balances, err := s.Engine.Balances(ctx, aff.ID)
	if err != nil {
		return nil, rpcErr(err)
	}
	out := &affiliatev1.GetMeResponse{
		AffiliateId: aff.ID, Tier: aff.Tier, State: aff.State, KycState: aff.KYCState,
		Kind: aff.Kind, QualityScore: aff.QualityScore,
	}
	for _, b := range balances {
		out.Balances = append(out.Balances, &affiliatev1.Balance{
			Currency: b.Currency, Product: b.Product,
			Payable: money.Proto(money.Must(b.Payable), b.Currency),
			Held:    money.Proto(money.Must(b.Held), b.Currency),
			Paid:    money.Proto(money.Must(b.Paid), b.Currency),
		})
	}
	return out, nil
}

func (s *Server) CreateLink(ctx context.Context, req *affiliatev1.CreateLinkRequest) (*affiliatev1.CreateLinkResponse, error) {
	partition := ""
	if claims := security.ClaimsFromContext(ctx); claims != nil {
		partition = claims.GetPartitionID()
	}
	aff, err := s.affiliate(ctx, partition)
	if err != nil {
		return nil, err
	}
	program, err := s.Engine.Store.ProgramByKey(ctx, aff.PartitionID, req.GetProgramKey())
	if err != nil {
		return nil, rpcErr(err)
	}
	link, err := s.Engine.CreateLink(ctx, aff, program, req.GetDestination(), req.GetCampaign(), req.GetSubId())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.CreateLinkResponse{LinkId: link.ID, Code: link.Code, Url: s.Engine.LinkURL(link.Code)}, nil
}

func (s *Server) ListLinks(ctx context.Context, req *affiliatev1.ListLinksRequest, stream affiliatev1connect.AffiliateServiceListLinksServerStream) error {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return err
	}
	limit := limitOf(req.GetSearch())
	rows, err := s.Engine.Store.Links(ctx, aff.ID, limit)
	if err != nil {
		return rpcErr(err)
	}
	for _, row := range rows {
		if err = stream.Send(&affiliatev1.ListLinksResponse{
			LinkId: row.ID, Code: row.Code, Destination: row.Destination, Campaign: row.Campaign,
			State: row.State, Url: s.Engine.LinkURL(row.Code),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) ListCommissions(ctx context.Context, req *commonv1.SearchRequest, stream affiliatev1connect.AffiliateServiceListCommissionsServerStream) error {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return err
	}
	rows, err := s.Engine.Store.LinesForAffiliate(ctx, aff.ID, limitOf(req))
	if err != nil {
		return rpcErr(err)
	}
	for _, row := range rows {
		if err = stream.Send(&affiliatev1.ListCommissionsResponse{Commission: summary(&row)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) GetCommissionTrace(ctx context.Context, req *affiliatev1.GetCommissionTraceRequest) (*affiliatev1.GetCommissionTraceResponse, error) {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return nil, err
	}
	trace, err := s.Engine.CommissionTrace(ctx, aff.ID, req.GetLineId())
	if err != nil {
		return nil, rpcErr(err)
	}
	out := &affiliatev1.GetCommissionTraceResponse{
		Commission: summary(&trace.Line), PlanVersion: trace.Version, RuleText: trace.PlanText,
	}
	for _, step := range trace.Steps {
		out.Steps = append(out.Steps, &affiliatev1.TraceStep{Stage: step.Stage, Summary: step.Summary, Ref: step.Ref, State: step.State})
	}
	for _, rule := range trace.Rules {
		out.Rules = append(out.Rules, &affiliatev1.FiredRule{
			RuleId: rule.RuleID, Name: rule.RuleID, Outcome: rule.Outcome, Reason: rule.Reason,
			DecidedAt: timestamppb.New(rule.CreatedAt),
		})
	}
	return out, nil
}

func (s *Server) ListPayouts(ctx context.Context, req *commonv1.SearchRequest, stream affiliatev1connect.AffiliateServiceListPayoutsServerStream) error {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return err
	}
	rows, err := s.Engine.Store.PayoutItems(ctx, aff.ID, limitOf(req))
	if err != nil {
		return rpcErr(err)
	}
	for _, row := range rows {
		if err = stream.Send(&affiliatev1.ListPayoutsResponse{
			PayoutItemId: row.ID, State: row.State, Currency: row.Currency,
			Gross: money.Proto(row.Gross, row.Currency), Withholding: money.Proto(row.Withholding, row.Currency),
			Net: money.Proto(row.Net, row.Currency), ProviderRefLast4: last4(row.ProviderRef), LedgerTxId: row.LedgerTxID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) GetStatement(ctx context.Context, req *affiliatev1.GetStatementRequest) (*affiliatev1.GetStatementResponse, error) {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return nil, err
	}
	body, head, err := s.Engine.StatementCSV(ctx, aff.ID, req.GetCurrency())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.GetStatementResponse{
		Format: "csv", Body: []byte(body), ChainHeadHash: head, Filename: "statement.csv",
	}, nil
}

func (s *Server) OpenDispute(ctx context.Context, req *affiliatev1.OpenDisputeRequest) (*affiliatev1.OpenDisputeResponse, error) {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return nil, err
	}
	row, err := s.Engine.OpenDispute(ctx, aff, req.GetSubjectId(), req.GetReason())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.OpenDisputeResponse{DisputeId: row.ID, State: row.State}, nil
}

func (s *Server) ListDisputes(ctx context.Context, _ *commonv1.SearchRequest, stream affiliatev1connect.AffiliateServiceListDisputesServerStream) error {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return err
	}
	rows, err := s.Engine.Store.Disputes(ctx, aff.ID)
	if err != nil {
		return rpcErr(err)
	}
	for _, row := range rows {
		if err = stream.Send(&affiliatev1.ListDisputesResponse{
			DisputeId: row.ID, SubjectId: row.SubjectID, Reason: row.Reason, State: row.State, Resolution: row.Resolution,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) SavePayoutMethod(ctx context.Context, req *affiliatev1.SavePayoutMethodRequest) (*affiliatev1.SavePayoutMethodResponse, error) {
	aff, err := s.affiliate(ctx, "")
	if err != nil {
		return nil, err
	}
	row, err := s.Engine.SavePayoutMethod(ctx, aff, req.GetRoute(), req.GetRecipientName(), req.GetAccount(), req.GetCurrency())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.SavePayoutMethodResponse{PayoutMethodId: row.ID}, nil
}

func (s *Server) SaveProgram(ctx context.Context, req *affiliatev1.SaveProgramRequest) (*affiliatev1.SaveProgramResponse, error) {
	id, n, err := s.Engine.SaveProgram(ctx, []byte(req.GetYaml()), req.GetPartitionId(), req.GetTenantId())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.SaveProgramResponse{ProgramId: id, PlansPublished: int32(n)}, nil
}

func (s *Server) PublishPlanVersion(ctx context.Context, req *affiliatev1.PublishPlanVersionRequest) (*affiliatev1.PublishPlanVersionResponse, error) {
	row, err := s.Engine.PublishPlanVersion(ctx, req.GetProgramKey(), []byte(req.GetRulesYaml()), req.GetPartitionId(), req.GetTenantId())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.PublishPlanVersionResponse{PlanVersionId: row.ID, RulesSha256: row.RulesSHA256}, nil
}

func (s *Server) RegisterConversionType(ctx context.Context, req *affiliatev1.RegisterConversionTypeRequest) (*affiliatev1.RegisterConversionTypeResponse, error) {
	program, err := s.Engine.Store.ProgramByKey(ctx, req.GetPartitionId(), req.GetProgramKey())
	if err != nil {
		return nil, rpcErr(err)
	}
	row := &models.ConversionType{ProgramID: program.ID, Key: req.GetKey(), Kind: req.GetKind(), Source: req.GetSource()}
	row.PartitionID = req.GetPartitionId()
	row.ID = ""
	if err = s.Engine.Store.Insert(ctx, row); err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.RegisterConversionTypeResponse{ConversionTypeId: row.ID}, nil
}

func (s *Server) ListReviewQueue(ctx context.Context, req *commonv1.SearchRequest, stream affiliatev1connect.ProgramAdminServiceListReviewQueueServerStream) error {
	rows, err := s.Engine.Store.OpenReviews(ctx, limitOf(req))
	if err != nil {
		return rpcErr(err)
	}
	for _, row := range rows {
		if err = stream.Send(&affiliatev1.ListReviewQueueResponse{Item: &affiliatev1.ReviewItem{
			ReviewId: row.ID, SubjectId: row.SubjectID, Reason: row.Reason, State: row.State,
		}}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) DecideReview(ctx context.Context, req *affiliatev1.DecideReviewRequest) (*affiliatev1.DecideReviewResponse, error) {
	decision := req.GetDecision()
	state := models.ReviewApproved
	if decision == "rejected" {
		state = models.ReviewRejected
	}
	won, err := s.Engine.Store.DecideReview(ctx, req.GetReviewId(), state, req.GetNote(), profileOf(ctx), time.Now().UTC())
	if err != nil {
		return nil, rpcErr(err)
	}
	if !won {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "review is no longer open")
	}
	if state == models.ReviewRejected {
		item, gErr := s.Engine.Store.Review(ctx, req.GetReviewId())
		if gErr == nil {
			_, _ = s.Engine.Store.RejectHeld(ctx, item.SubjectID, "review", time.Now().UTC())
		}
	} else {
		item, gErr := s.Engine.Store.Review(ctx, req.GetReviewId())
		if gErr == nil {
			_ = s.Engine.Store.ClearFlags(ctx, item.SubjectID)
		}
	}
	return &affiliatev1.DecideReviewResponse{State: state}, nil
}

func (s *Server) ResolveDispute(ctx context.Context, req *affiliatev1.ResolveDisputeRequest) (*affiliatev1.ResolveDisputeResponse, error) {
	won, err := s.Engine.Store.ResolveDispute(ctx, req.GetDisputeId(), req.GetResolution(), "", time.Now().UTC())
	if err != nil {
		return nil, rpcErr(err)
	}
	if !won {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "dispute is not open")
	}
	return &affiliatev1.ResolveDisputeResponse{State: models.DisputeResolved}, nil
}

func (s *Server) SetAffiliateTier(ctx context.Context, req *affiliatev1.SetAffiliateTierRequest) (*affiliatev1.SetAffiliateTierResponse, error) {
	if err := s.Engine.Store.SetTier(ctx, req.GetAffiliateId(), req.GetTier(), int(req.GetContractHoldDays())); err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.SetAffiliateTierResponse{Tier: req.GetTier()}, nil
}

func (s *Server) VerifyChain(ctx context.Context, req *affiliatev1.VerifyChainRequest) (*affiliatev1.VerifyChainResponse, error) {
	ok, n, head, mismatch, err := s.Engine.VerifyChain(ctx, req.GetAffiliateId())
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.VerifyChainResponse{Ok: ok, Events: int32(n), HeadHash: head, MismatchSeq: mismatch}, nil
}

func (s *Server) JobRun(ctx context.Context, req *affiliatev1.JobRunRequest) (*affiliatev1.JobRunResponse, error) {
	name := jobName(req.GetJob())
	res, err := s.Engine.RunJob(ctx, name, int(req.GetBatchSize()))
	if err != nil {
		return nil, rpcErr(err)
	}
	return &affiliatev1.JobRunResponse{Processed: int32(res.Processed), More: res.More}, nil
}

func jobName(job affiliatev1.AffiliateJob) string {
	switch job {
	case affiliatev1.AffiliateJob_HOLD_RELEASE:
		return "HOLD_RELEASE"
	case affiliatev1.AffiliateJob_TOUCH_EXPIRY:
		return "TOUCH_EXPIRY"
	case affiliatev1.AffiliateJob_FRAUD_RESCORE:
		return "FRAUD_RESCORE"
	case affiliatev1.AffiliateJob_RECURRING_SWEEP:
		return "RECURRING_SWEEP"
	case affiliatev1.AffiliateJob_PAYOUT_BATCH:
		return "PAYOUT_BATCH"
	case affiliatev1.AffiliateJob_PAYOUT_RECONCILE:
		return "PAYOUT_RECONCILE"
	case affiliatev1.AffiliateJob_QUALITY_SCORES:
		return "QUALITY_SCORES"
	case affiliatev1.AffiliateJob_EVIDENCE_SEAL:
		return "EVIDENCE_SEAL"
	case affiliatev1.AffiliateJob_STATEMENT_CLOSE:
		return "STATEMENT_CLOSE"
	case affiliatev1.AffiliateJob_RETENTION_PURGE:
		return "RETENTION_PURGE"
	default:
		return ""
	}
}

func summary(row *models.CommissionLine) *affiliatev1.CommissionSummary {
	out := &affiliatev1.CommissionSummary{
		LineId: row.ID, State: row.State, Currency: row.Currency, RuleId: row.RuleID,
		PlanVersionId: row.PlanVersionID, Product: row.Product, HoldReason: row.HoldReason,
		RiskScore: int32(row.RiskScore), ReferralAlias: row.ReferralAlias,
		ConversionType: row.ConversionType, CycleNo: int32(row.CycleNo),
		Amount: money.Proto(row.Amount, row.Currency),
	}
	if row.HoldUntil != nil {
		out.HoldUntil = timestamppb.New(*row.HoldUntil)
	}
	return out
}

func limitOf(req *commonv1.SearchRequest) int {
	if req == nil || req.GetCursor() == nil || req.GetCursor().GetLimit() <= 0 {
		return 50
	}
	return int(req.GetCursor().GetLimit())
}

func last4(s string) string {
	if len(s) <= 4 {
		return s
	}
	return s[len(s)-4:]
}
