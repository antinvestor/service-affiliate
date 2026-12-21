// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Document is a program file synced at setup or published by an admin.
type Document struct {
	Program          string      `yaml:"program" json:"program"`
	Partition        string      `yaml:"partition" json:"partition"`
	BillingDiscount  bool        `yaml:"billing_discount" json:"billing_discount"`
	DestinationHosts []string    `yaml:"destination_hosts" json:"destination_hosts"`
	Markets          []string    `yaml:"markets" json:"markets"`
	Attribution      Attribution `yaml:"attribution" json:"attribution"`
	ConversionTypes  []ConvType  `yaml:"conversion_types" json:"conversion_types"`
	Plans            []Plan      `yaml:"plans" json:"plans"`
}

// Attribution is how a program gives credit.
type Attribution struct {
	Model           string `yaml:"model" json:"model"`
	TouchWindowDays int    `yaml:"touch_window_days" json:"touch_window_days"`
	CouponOverride  string `yaml:"coupon_override" json:"coupon_override"`
}

// ConvType is one accepted fact.
type ConvType struct {
	Key    string `yaml:"key" json:"key"`
	Kind   string `yaml:"kind" json:"kind"`
	Source string `yaml:"source" json:"source"`
}

// Plan is one immutable version.
type Plan struct {
	Key       string         `yaml:"key" json:"key"`
	Version   int            `yaml:"version" json:"version"`
	AppliesTo AppliesTo      `yaml:"applies_to" json:"applies_to"`
	Rules     []Rule         `yaml:"rules" json:"rules"`
	HoldDays  map[string]int `yaml:"hold_days" json:"hold_days"`
}

// AppliesTo limits a plan to a product and billing plans.
type AppliesTo struct {
	Product      string   `yaml:"product" json:"product"`
	BillingPlans []string `yaml:"billing_plans" json:"billing_plans"`
}

// Rule is one commission rule.
type Rule struct {
	ID                string     `yaml:"id" json:"id"`
	On                string     `yaml:"on" json:"on"`
	Pay               *Pay       `yaml:"pay" json:"pay,omitempty"`
	OncePer           string     `yaml:"once_per" json:"once_per,omitempty"`
	Recurring         *Recurring `yaml:"recurring" json:"recurring,omitempty"`
	Cap               *Cap       `yaml:"cap" json:"cap,omitempty"`
	Gate              *Gate      `yaml:"gate" json:"gate,omitempty"`
	Tiers             []Tier     `yaml:"tiers" json:"tiers,omitempty"`
	FirstPurchaseOnly bool       `yaml:"first_purchase_only" json:"first_purchase_only,omitempty"`
}

// Pay is a flat map and/or a percent of the net base.
type Pay struct {
	Flat    map[string]string `yaml:"flat" json:"flat,omitempty"`
	Percent string            `yaml:"percent" json:"percent,omitempty"`
	Max     map[string]string `yaml:"max" json:"max,omitempty"`
}

// Recurring limits how long a share keeps paying.
type Recurring struct {
	Cycles   int  `yaml:"cycles" json:"cycles,omitempty"`
	Months   int  `yaml:"months" json:"months,omitempty"`
	Lifetime bool `yaml:"lifetime" json:"lifetime,omitempty"`
}

// Cap is a per-subject ceiling. HOLD_RELEASE clips with an adjustment line.
type Cap struct {
	PerSubject map[string]string `yaml:"per_subject" json:"per_subject,omitempty"`
}

// Gate holds a line until the required quality facts arrive.
type Gate struct {
	Requires   []string `yaml:"requires" json:"requires"`
	WithinDays int      `yaml:"within_days" json:"within_days"`
}

// Tier is a volume bonus evaluated at statement close.
type Tier struct {
	MinConversions int    `yaml:"min_conversions" json:"min_conversions"`
	BonusPercent   string `yaml:"bonus_percent" json:"bonus_percent"`
}

// ParseYAML reads a program document.
func ParseYAML(raw []byte) (Document, error) {
	var doc Document
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return Document{}, fmt.Errorf("parse program yaml: %w", err)
	}
	if doc.Program == "" {
		return Document{}, fmt.Errorf("parse program yaml: program key is required")
	}
	if doc.Attribution.Model == "" {
		doc.Attribution.Model = "last_click"
	}
	if doc.Attribution.TouchWindowDays == 0 {
		doc.Attribution.TouchWindowDays = 30
	}
	return doc, nil
}

// CouponDays reads "within_7_days_of_signup" as 7. Empty means no override.
func CouponDays(policy string) int {
	policy = strings.TrimSpace(policy)
	if policy == "" {
		return 0
	}
	fields := strings.Split(policy, "_")
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err == nil {
			return n
		}
	}
	return 0
}

// Canonical JSON of a plan body, used as the immutable hash.
func Hash(plan Plan) (string, string, error) {
	body, err := json.Marshal(plan)
	if err != nil {
		return "", "", fmt.Errorf("hash plan: %w", err)
	}
	sum := sha256.Sum256(body)
	return string(body), hex.EncodeToString(sum[:]), nil
}

// DecodePlan restores a published plan from its stored JSON.
func DecodePlan(raw string) (Plan, error) {
	var plan Plan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return Plan{}, fmt.Errorf("decode plan: %w", err)
	}
	return plan, nil
}
