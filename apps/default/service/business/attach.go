// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// AttachProfile freezes one active attribution per program and subject.
func (e *Engine) AttachProfile(ctx context.Context, in AttachIn) (AttachOut, error) {
	if err := ctx.Err(); err != nil {
		return AttachOut{}, err
	}
	if in.ProfileID == "" || in.ProgramKey == "" {
		return AttachOut{}, fmt.Errorf("%w: profile and program are required", repository.ErrInvalid)
	}
	program, err := e.programByKey(ctx, in.Partition, in.ProgramKey)
	if err != nil {
		return AttachOut{}, err
	}
	existing, err := e.Store.ActiveAttribution(ctx, program.ID, in.ProfileID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return AttachOut{}, err
	}
	if existing != nil && !e.couponSupersedes(program, existing, in.Coupon) {
		return AttachOut{
			AttributionID: existing.ID, State: existing.State, Model: existing.Model,
			AffiliateID: existing.AffiliateID, Credited: true,
		}, nil
	}
	touch, model, credited, decisions := e.pickTouch(ctx, program, in)
	affiliateID := ""
	if touch != nil {
		affiliateID = touch.AffiliateID
	}
	if in.Coupon != "" {
		code, cErr := e.Store.CodeByValue(ctx, program.PartitionID, in.Coupon)
		if cErr == nil {
			affiliateID = code.AffiliateID
			model = "coupon"
			credited = true
		}
	}
	if affiliateID == "" || !credited {
		return AttachOut{State: "none", Credited: false}, nil
	}
	aff, err := e.Store.Affiliate(ctx, affiliateID)
	if err != nil {
		return AttachOut{}, err
	}
	more := e.attachFraud(ctx, program, aff, in, touch)
	decisions = append(decisions, more...)
	return e.persistAttribution(ctx, program, existing, touch, in, affiliateID, model, credited, decisions)
}

func (e *Engine) persistAttribution(ctx context.Context, program *models.Program, existing *models.Attribution, touch *models.Touch, in AttachIn, affiliateID, model string, credited bool, decisions []Decision) (AttachOut, error) {
	state := models.AttrActive
	if hardReject(decisions) {
		state = models.AttrVoided
		credited = false
	}
	if existing != nil && state == models.AttrActive {
		won, uErr := e.supersede(ctx, existing)
		if uErr != nil {
			return AttachOut{}, uErr
		}
		if !won {
			again, _ := e.Store.ActiveAttribution(ctx, program.ID, in.ProfileID)
			if again != nil {
				return AttachOut{AttributionID: again.ID, State: again.State, Model: again.Model, AffiliateID: again.AffiliateID, Credited: true}, nil
			}
		}
	}
	row := &models.Attribution{
		SubjectProfileID: in.ProfileID, ProgramID: program.ID, AffiliateID: affiliateID,
		Model: model, RuleVersion: e.Fraud.version(), State: state, FrozenAt: e.now(),
		EmailHash: in.EmailHash, PhoneHash: in.PhoneHash, DeviceID: in.DeviceID,
		Country: in.Country, ReferralAlias: e.alias(affiliateID, in.ProfileID),
	}
	if touch != nil {
		row.TouchID = touch.ID
		row.IPNetHash = touch.IPNetHash
		if row.DeviceID == "" {
			row.DeviceID = touch.DeviceID
		}
	}
	if existing != nil {
		row.SupersedesID = existing.ID
	}
	row.ID = repository.NewID()
	row.TenantID = in.Tenant
	row.PartitionID = program.PartitionID
	if err := e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		again, gErr := e.Store.ActiveAttribution(ctx, program.ID, in.ProfileID)
		if gErr != nil {
			return AttachOut{}, gErr
		}
		return AttachOut{AttributionID: again.ID, State: again.State, Model: again.Model, AffiliateID: again.AffiliateID, Credited: again.State == models.AttrActive}, nil
	} else if err != nil {
		return AttachOut{}, err
	}
	for _, d := range decisions {
		_ = e.saveDecision(ctx, in.Tenant, program.PartitionID, "attribution", row.ID, d)
	}
	_ = e.appendEvidence(ctx, in.Tenant, program.PartitionID, affiliateID, "attribution", row.ID, map[string]string{
		"model": model, "state": state, "alias": row.ReferralAlias,
	})
	e.publish(ctx, "affiliate.attribution.created", map[string]string{"id": row.ID, "state": state})
	return AttachOut{AttributionID: row.ID, State: state, Model: model, AffiliateID: affiliateID, Credited: credited && state == models.AttrActive}, nil
}

func (e *Engine) couponSupersedes(program *models.Program, existing *models.Attribution, coupon string) bool {
	if coupon == "" || program.CouponOverrideDays <= 0 {
		return false
	}
	return e.now().Before(existing.FrozenAt.Add(time.Duration(program.CouponOverrideDays) * 24 * time.Hour))
}

func (e *Engine) supersede(ctx context.Context, existing *models.Attribution) (bool, error) {
	res := e.Store
	_ = res
	won, err := updateState(ctx, e, existing.ID)
	return won, err
}

func updateState(ctx context.Context, e *Engine, id string) (bool, error) {
	db := e.Store
	// Conditional update lives on the store so two coupon races cannot both stay active.
	return db.Supersede(ctx, id, e.now())
}

func (e *Engine) pickTouch(ctx context.Context, program *models.Program, in AttachIn) (*models.Touch, string, bool, []Decision) {
	if in.ClickID == "" {
		return nil, program.AttributionModel, false, nil
	}
	touch, err := e.Store.TouchByClick(ctx, in.ClickID)
	if err != nil {
		return nil, "", false, nil
	}
	var decisions []Decision
	grace := e.Fraud.BeaconGrace
	if grace == 0 {
		grace = 30 * time.Second
	}
	fast := e.Fraud.FastSignup
	if fast == 0 {
		fast = 10 * time.Second
	}
	if touch.IsBot || touch.Rejected || touch.Throttled {
		return touch, program.AttributionModel, false, decisions
	}
	if touch.BeaconAt == nil && e.now().Sub(touch.LandedAt) >= grace {
		decisions = append(decisions, Decision{Rule: "F12", Outcome: models.OutcomeReject, Hard: true,
			Reason: "No page beacon arrived for this click", Category: "beacon"})
		return touch, program.AttributionModel, false, decisions
	}
	if e.now().Sub(touch.LandedAt) < fast {
		decisions = append(decisions, Decision{Rule: "F8", Outcome: models.OutcomeHold, Delta: 30,
			Reason: "The click and the signup were too close together", Category: "timing"})
		return touch, program.AttributionModel, false, decisions
	}
	window := time.Duration(program.TouchWindowDays) * 24 * time.Hour
	if window == 0 {
		window = 30 * 24 * time.Hour
	}
	if e.now().Sub(touch.LandedAt) > window {
		return touch, program.AttributionModel, false, nil
	}
	return touch, program.AttributionModel, true, decisions
}

func (e *Engine) attachFraud(ctx context.Context, program *models.Program, aff *models.Affiliate, in AttachIn, touch *models.Touch) []Decision {
	var out []Decision
	if in.ProfileID == aff.ProfileID {
		out = append(out, Decision{Rule: "F1", Outcome: models.OutcomeReject, Hard: true,
			Reason: "A partner cannot earn on their own profile", Category: "identity"})
	} else if same, err := e.profiles().MergedWith(ctx, in.ProfileID, aff.ProfileID); err == nil && same {
		out = append(out, Decision{Rule: "F1", Outcome: models.OutcomeReject, Hard: true,
			Reason: "A partner cannot earn on a merged profile", Category: "identity"})
	}
	device, ipNet, ua, _ := e.profiles().Session(ctx, aff.ProfileID)
	if touch != nil && ((device != "" && touch.DeviceID == device) || (ipNet != "" && ua != "" && touch.IPNetHash == ipNet && touch.UAHash == ua)) {
		out = append(out, Decision{Rule: "F3", Outcome: models.OutcomeHold, Delta: 40,
			Reason: "This signup shares a device or network with the partner", Category: "device"})
	}
	dup, _ := e.Store.DuplicateContact(ctx, program.ID, in.EmailHash, in.PhoneHash, in.DeviceID, in.ProfileID)
	if dup {
		out = append(out, Decision{Rule: "F4", Outcome: models.OutcomeHold, Delta: 35,
			Reason: "This signup matches another referred account", Category: "contact"})
	}
	if e.disposable(in.EmailDomain) {
		out = append(out, Decision{Rule: "F7", Outcome: models.OutcomeHold, Delta: 15,
			Reason: "The email domain is disposable, so bounty rules are blocked", Category: "email domain"})
	}
	return out
}
