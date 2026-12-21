// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/plan"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// SaveProgram upserts a program and publishes each plan version once.
func (e *Engine) SaveProgram(ctx context.Context, raw []byte, partition, tenant string) (string, int, error) {
	doc, err := plan.ParseYAML(raw)
	if err != nil {
		return "", 0, err
	}
	if partition == "" || strings.HasPrefix(partition, "<") {
		partition = doc.Partition
	}
	if partition == "" || strings.HasPrefix(partition, "<") {
		return "", 0, fmt.Errorf("%w: a real partition id is required", repository.ErrInvalid)
	}
	products := make([]string, 0, len(doc.Plans))
	for _, p := range doc.Plans {
		if p.AppliesTo.Product != "" {
			products = append(products, p.AppliesTo.Product)
		}
	}
	productJSON, _ := json.Marshal(products)
	hostJSON, _ := json.Marshal(doc.DestinationHosts)
	marketJSON, _ := json.Marshal(doc.Markets)
	holdJSON, _ := json.Marshal(e.Holds)
	existing, err := e.Store.ProgramByKey(ctx, partition, doc.Program)
	if errors.Is(err, repository.ErrNotFound) {
		existing = &models.Program{
			Key: doc.Program, ProductKeys: string(productJSON),
			AttributionModel: doc.Attribution.Model, TouchWindowDays: doc.Attribution.TouchWindowDays,
			CouponOverrideDays:     plan.CouponDays(doc.Attribution.CouponOverride),
			BillingDiscountEnabled: doc.BillingDiscount, DestinationHosts: string(hostJSON),
			Markets: string(marketJSON), DefaultHoldJSON: string(holdJSON),
		}
		existing.ID = repository.NewID()
		existing.TenantID = tenant
		existing.PartitionID = partition
		if err = e.Store.Insert(ctx, existing); err != nil && !errors.Is(err, repository.ErrDuplicate) {
			return "", 0, err
		}
		if errors.Is(err, repository.ErrDuplicate) {
			existing, err = e.Store.ProgramByKey(ctx, partition, doc.Program)
			if err != nil {
				return "", 0, err
			}
		}
	} else if err != nil {
		return "", 0, err
	}
	published := 0
	for _, p := range doc.Plans {
		if _, pErr := e.publishPlan(ctx, existing, p, tenant, partition); pErr != nil {
			return existing.ID, published, pErr
		}
		published++
	}
	for _, ct := range doc.ConversionTypes {
		row := &models.ConversionType{ProgramID: existing.ID, Key: ct.Key, Kind: ct.Kind, Source: ct.Source}
		row.ID = repository.NewID()
		row.TenantID = tenant
		row.PartitionID = partition
		if err = e.Store.Insert(ctx, row); err != nil && !errors.Is(err, repository.ErrDuplicate) {
			return existing.ID, published, err
		}
	}
	return existing.ID, published, nil
}

func (e *Engine) publishPlan(ctx context.Context, program *models.Program, p plan.Plan, tenant, partition string) (*models.PlanVersion, error) {
	body, sum, err := plan.Hash(p)
	if err != nil {
		return nil, err
	}
	existing, err := e.Store.PlanVersion(ctx, program.ID, p.Key, p.Version)
	if err == nil {
		if existing.RulesSHA256 != sum {
			return nil, fmt.Errorf("%w: plan %s v%d is immutable", repository.ErrInvalid, p.Key, p.Version)
		}
		return existing, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	plans, _ := json.Marshal(p.AppliesTo.BillingPlans)
	holds, _ := json.Marshal(p.HoldDays)
	row := &models.PlanVersion{
		ProgramID: program.ID, PlanKey: p.Key, PlanVersion: p.Version,
		RulesJSON: body, RulesSHA256: sum, PublishedAt: e.now(),
		Product: p.AppliesTo.Product, BillingPlans: string(plans), HoldJSON: string(holds),
	}
	row.ID = repository.NewID()
	row.TenantID = tenant
	row.PartitionID = partition
	if err = e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		return e.Store.PlanVersion(ctx, program.ID, p.Key, p.Version)
	}
	return row, err
}

// PublishPlanVersion publishes one immutable version from a YAML plan object.
func (e *Engine) PublishPlanVersion(ctx context.Context, programKey string, raw []byte, partition, tenant string) (*models.PlanVersion, error) {
	wrapped, err := plan.ParseYAML(append([]byte("program: inline\nplans:\n- "), indentPlan(raw)...))
	if err != nil || len(wrapped.Plans) == 0 {
		return nil, fmt.Errorf("%w: plan yaml", repository.ErrInvalid)
	}
	program, err := e.programByKey(ctx, partition, programKey)
	if err != nil {
		return nil, err
	}
	return e.publishPlan(ctx, program, wrapped.Plans[0], tenant, partition)
}

func indentPlan(raw []byte) []byte {
	lines := strings.Split(string(raw), "\n")
	var b strings.Builder
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if i == 0 {
			b.WriteString(line)
		} else {
			b.WriteString("\n  ")
			b.WriteString(line)
		}
	}
	return []byte(b.String())
}

// Enroll creates an individual or business affiliate and a typed code.
func (e *Engine) Enroll(ctx context.Context, programKey, partition, tenant, profile, kind, handle, org, residency, tin string) (*models.Affiliate, *models.Code, error) {
	if profile == "" || programKey == "" {
		return nil, nil, fmt.Errorf("%w: profile and program are required", repository.ErrInvalid)
	}
	if kind == "" {
		kind = models.KindIndividual
	}
	if kind != models.KindIndividual && kind != models.KindBusiness {
		return nil, nil, fmt.Errorf("%w: kind must be individual or business", repository.ErrInvalid)
	}
	program, err := e.programByKey(ctx, partition, programKey)
	if err != nil {
		return nil, nil, err
	}
	existing, err := e.Store.AffiliateByProfile(ctx, partition, profile)
	if err == nil {
		code, cErr := e.ensureCode(ctx, existing, program)
		return existing, code, cErr
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, nil, err
	}
	kyc, _, _ := e.profiles().KYC(ctx, profile)
	tier := models.TierT0
	if kyc == models.KYCVerified {
		tier = models.TierT1
	}
	if kyc == "" {
		kyc = models.KYCUnverified
	}
	row := &models.Affiliate{
		ProfileID: profile, Kind: kind, DisplayHandle: handle, OrganisationName: org,
		Tier: tier, State: models.AffiliateActive, KYCState: kyc, TaxResidency: residency, TIN: tin,
	}
	row.ID = repository.NewID()
	row.TenantID = tenant
	row.PartitionID = partition
	if err = e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		row, err = e.Store.AffiliateByProfile(ctx, partition, profile)
		if err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, err
	}
	code, err := e.ensureCode(ctx, row, program)
	return row, code, err
}

func (e *Engine) ensureCode(ctx context.Context, aff *models.Affiliate, program *models.Program) (*models.Code, error) {
	code := &models.Code{
		AffiliateID: aff.ID, ProgramID: program.ID,
		Code: strings.ToLower(repository.NewID()[:8]),
	}
	code.ID = repository.NewID()
	code.TenantID = aff.TenantID
	code.PartitionID = aff.PartitionID
	err := e.Store.Insert(ctx, code)
	if errors.Is(err, repository.ErrDuplicate) {
		return code, nil
	}
	return code, err
}

// ResolveCode looks up a typed code. Billing discounts stay off unless the program opts in.
func (e *Engine) ResolveCode(ctx context.Context, partition, code string) (*models.Code, *models.Program, error) {
	row, err := e.Store.CodeByValue(ctx, partition, code)
	if err != nil {
		return nil, nil, err
	}
	program, err := e.Store.Program(ctx, row.ProgramID)
	if err != nil {
		return nil, nil, err
	}
	if !program.BillingDiscountEnabled {
		row.BillingDiscountID = ""
	}
	return row, program, nil
}
