// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// FraudConfig is versioned rule config. Thresholds stay off the affiliate page.
type FraudConfig struct {
	Version              string
	ClusterLimit         int
	VelocityMultiplier   float64
	VelocityFloorPerHour int
	RefundRate           float64
	FastSignup           time.Duration
	BeaconGrace          time.Duration
	Disposable           map[string]struct{}
	DenyHosts            map[string]struct{}
	DenySubs             map[string]struct{}
}

func (f FraudConfig) version() string {
	if f.Version == "" {
		return "1"
	}
	return f.Version
}

func (f FraudConfig) clusterLimit() int {
	if f.ClusterLimit <= 0 {
		return 5
	}
	return f.ClusterLimit
}

func (f FraudConfig) refundRate() float64 {
	if f.RefundRate <= 0 {
		return 0.05
	}
	return f.RefundRate
}

// Decision is one fired rule.
type Decision struct {
	Rule     string
	Outcome  string
	Delta    int
	Reason   string
	Hard     bool
	Category string
	Inputs   map[string]string
}

func (e *Engine) saveDecision(ctx context.Context, tenant, partition, subjectType, subjectID string, d Decision) error {
	raw, err := json.Marshal(map[string]any{
		"hash":     inputsHash(d.Inputs),
		"category": d.Category,
	})
	if err != nil {
		return err
	}
	row := &models.FraudDecision{
		SubjectType: subjectType,
		SubjectID:   subjectID,
		RuleID:      d.Rule,
		RuleVersion: e.Fraud.version(),
		Outcome:     d.Outcome,
		ScoreDelta:  d.Delta,
		InputsJSON:  string(raw),
		Reason:      d.Reason,
		DecidedBy:   "engine",
	}
	row.ID = repository.NewID()
	row.TenantID = tenant
	row.PartitionID = partition
	err = e.Store.Insert(ctx, row)
	if err == repository.ErrDuplicate {
		return nil
	}
	return err
}

func scoreOf(ds []Decision) int {
	sum := 0
	for _, d := range ds {
		if d.Delta > 0 {
			sum += d.Delta
		}
	}
	if sum > 100 {
		return 100
	}
	return sum
}

func hardReject(ds []Decision) bool {
	for _, d := range ds {
		if d.Hard {
			return true
		}
	}
	return false
}

func blockBounty(ds []Decision) bool {
	for _, d := range ds {
		if d.Rule == "F7" {
			return true
		}
	}
	return false
}

func (e *Engine) disposable(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false
	}
	set := e.Fraud.Disposable
	if len(set) == 0 {
		set = defaultDisposable
	}
	_, ok := set[domain]
	return ok
}

var defaultDisposable = map[string]struct{}{
	"mailinator.com": {}, "guerrillamail.com": {}, "yopmail.com": {},
	"tempmail.com": {}, "10minutemail.com": {}, "trashmail.com": {},
}

func (e *Engine) deniedHost(host, sub string) bool {
	if _, ok := e.Fraud.DenyHosts[strings.ToLower(host)]; ok {
		return true
	}
	_, ok := e.Fraud.DenySubs[sub]
	return ok
}

// edgeFraud is F11, F12 and F6 at click time.
func (e *Engine) geoFraud(program *models.Program, ev Event) []Decision {
	if ev.Country == "" || program == nil {
		return nil
	}
	var markets []string
	_ = json.Unmarshal([]byte(program.Markets), &markets)
	country := strings.ToUpper(ev.Country)
	for _, m := range markets {
		if strings.EqualFold(m, country) {
			return nil
		}
	}
	if len(markets) == 0 {
		return nil
	}
	return []Decision{{
		Rule: "F10", Outcome: models.OutcomeHold, Delta: 15,
		Reason: "The billing country is outside this program's markets", Category: "country",
	}}
}

func (e *Engine) edgeFraud(ctx context.Context, affiliateID, host, sub, ua string, landed time.Time) []Decision {
	var out []Decision
	if uaClass(ua) == "bot" {
		out = append(out, Decision{Rule: "F12", Outcome: models.OutcomeReject, Delta: 0, Hard: true,
			Reason: "Bot traffic is not attributable", Category: "user agent"})
	}
	if e.deniedHost(host, sub) {
		out = append(out, Decision{Rule: "F11", Outcome: models.OutcomeReject, Delta: 0, Hard: true,
			Reason: "This traffic source is not eligible", Category: "referrer"})
	}
	floor := e.Fraud.VelocityFloorPerHour
	if floor <= 0 {
		floor = 30
	}
	k := e.Fraud.VelocityMultiplier
	if k <= 0 {
		k = 5
	}
	hourAgo := landed.Add(-time.Hour)
	n, err := e.Store.CountTouchesSince(ctx, affiliateID, hourAgo)
	if err == nil && n > int64(float64(floor)*k) {
		out = append(out, Decision{Rule: "F6", Outcome: models.OutcomeHold, Delta: 20,
			Reason: "Clicks are arriving faster than this partner's usual pace", Category: "velocity"})
	}
	return out
}
