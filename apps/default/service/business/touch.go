// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// RecordTouch stores a click. Bots and denied sources are kept but never credited.
func (e *Engine) RecordTouch(ctx context.Context, in TouchIn) (TouchOut, error) {
	if err := ctx.Err(); err != nil {
		return TouchOut{}, err
	}
	if in.ClickID != "" && in.Beacon {
		if err := e.Store.MarkBeacon(ctx, in.ClickID, e.now()); err != nil {
			return TouchOut{}, fmt.Errorf("beacon: %w", err)
		}
		return TouchOut{ClickID: in.ClickID, Attributable: true}, nil
	}
	program, affiliateID, linkID, codeID, sub, err := e.resolveCode(ctx, in)
	if err != nil {
		return TouchOut{}, err
	}
	decisions := e.edgeFraud(ctx, affiliateID, hostOf(in.Referrer), sub, in.UserAgent, e.now())
	bot := uaClass(in.UserAgent) == "bot"
	rejected := ""
	throttled := false
	for _, d := range decisions {
		if d.Rule == "F12" {
			bot = true
		}
		if d.Hard && d.Rule == "F11" {
			rejected = d.Rule
		}
		if d.Rule == "F6" {
			throttled = true
		}
		_ = e.saveDecision(ctx, in.Tenant, program.PartitionID, "touch", in.Code, d)
	}
	click := in.ClickID
	if click == "" {
		click = "atc_" + repository.NewID()
	}
	row := &models.Touch{
		ClickID: click, LinkID: linkID, CodeID: codeID, AffiliateID: affiliateID, ProgramID: program.ID,
		IPHash: e.mac("ip", in.IP), IPNetHash: e.mac("net", ipNetString(in.IP)),
		UAHash: e.mac("ua", in.UserAgent), UAClass: uaClass(in.UserAgent), DeviceID: in.DeviceID,
		ReferrerHost: hostOf(in.Referrer), Country: strings.ToUpper(in.Country),
		IsBot: bot, Rejected: rejected != "", RejectRule: rejected, Throttled: throttled,
		LandedAt: e.now(), ProfileID: in.ProfileID, SubID: sub,
	}
	row.ID = repository.NewID()
	row.TenantID = in.Tenant
	row.PartitionID = program.PartitionID
	if err = e.Store.Insert(ctx, row); err != nil && !errors.Is(err, repository.ErrDuplicate) {
		return TouchOut{}, fmt.Errorf("touch: %w", err)
	}
	_ = e.appendEvidence(ctx, in.Tenant, program.PartitionID, affiliateID, "touch", row.ID, map[string]string{
		"click_id": click, "bot": fmt.Sprint(bot), "rejected": rejected,
	})
	e.publish(ctx, "affiliate.touch.recorded", map[string]string{"click_id": click})
	return TouchOut{
		ClickID: click, Attributable: !bot && rejected == "" && !throttled,
		Bot: bot, RejectedRule: rejected,
	}, nil
}

func (e *Engine) resolveCode(ctx context.Context, in TouchIn) (*models.Program, string, string, string, string, error) {
	if in.Code == "" {
		return nil, "", "", "", "", fmt.Errorf("%w: code is required", repository.ErrInvalid)
	}
	if link, err := e.Store.LinkByCode(ctx, in.Code); err == nil {
		program, pErr := e.Store.Program(ctx, link.ProgramID)
		if pErr != nil {
			return nil, "", "", "", "", pErr
		}
		return program, link.AffiliateID, link.ID, "", link.SubID, nil
	}
	partition := in.Partition
	if partition == "" && in.ProgramKey != "" {
		return nil, "", "", "", "", fmt.Errorf("%w: partition is required", repository.ErrInvalid)
	}
	code, err := e.Store.CodeByValue(ctx, partition, in.Code)
	if err != nil {
		return nil, "", "", "", "", fmt.Errorf("unknown code: %w", err)
	}
	program, err := e.Store.Program(ctx, code.ProgramID)
	if err != nil {
		return nil, "", "", "", "", err
	}
	return program, code.AffiliateID, "", code.ID, "", nil
}

func (e *Engine) programByKey(ctx context.Context, partition, key string) (*models.Program, error) {
	row, err := e.Store.ProgramByKey(ctx, partition, key)
	if err != nil {
		return nil, fmt.Errorf("program %s: %w", key, err)
	}
	return row, nil
}

func hostsOf(raw string) []string {
	var hosts []string
	_ = json.Unmarshal([]byte(raw), &hosts)
	return hosts
}

func allowedHost(program *models.Program, destination string) bool {
	host := hostOf(destination)
	if host == "" {
		return false
	}
	for _, allowed := range hostsOf(program.DestinationHosts) {
		if strings.EqualFold(allowed, host) {
			return true
		}
	}
	return len(hostsOf(program.DestinationHosts)) == 0
}

// CreateLink mints a tracking code on an allow-listed destination.
func (e *Engine) CreateLink(ctx context.Context, affiliate *models.Affiliate, program *models.Program, destination, campaign, sub string) (*models.Link, error) {
	if !allowedHost(program, destination) {
		return nil, fmt.Errorf("%w: destination host is not allow-listed", repository.ErrInvalid)
	}
	row := &models.Link{
		AffiliateID: affiliate.ID, ProgramID: program.ID,
		Code: linkCode(), Destination: destination,
		Campaign: campaign, SubID: sub, State: models.AffiliateActive,
	}
	row.ID = repository.NewID()
	row.TenantID = affiliate.TenantID
	row.PartitionID = affiliate.PartitionID
	if err := e.Store.Insert(ctx, row); errors.Is(err, repository.ErrDuplicate) {
		row.Code = strings.ToLower(repository.NewID()[:8])
		row.ID = repository.NewID()
		if err = e.Store.Insert(ctx, row); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return row, nil
}

// LinkURL is the public tracking edge. It does not use the redirect service.
func linkCode() string {
	id := repository.NewID()
	if len(id) >= 8 {
		return strings.ToLower(id[len(id)-8:])
	}
	return strings.ToLower(id)
}

func (e *Engine) LinkURL(code string) string {
	base := strings.TrimRight(e.PublicBase, "/")
	if base == "" {
		base = "https://api.stawi.org"
	}
	return base + "/affiliate/go/" + code
}

// Go resolves a code for the HTTP edge.
func (e *Engine) Go(ctx context.Context, code, ip, ua, referrer, country string) (dest, click string, err error) {
	link, err := e.Store.LinkByCode(ctx, code)
	if err != nil {
		return "", "", err
	}
	program, err := e.Store.Program(ctx, link.ProgramID)
	if err != nil {
		return "", "", err
	}
	out, err := e.RecordTouch(ctx, TouchIn{
		ProgramKey: program.Key, Code: code, Partition: program.PartitionID, Tenant: program.TenantID,
		IP: ip, UserAgent: ua, Referrer: referrer, Country: country,
	})
	if err != nil {
		return "", "", err
	}
	target := link.Destination
	if out.Attributable {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + "aff_click=" + out.ClickID
		click = out.ClickID
	}
	return target, click, nil
}
