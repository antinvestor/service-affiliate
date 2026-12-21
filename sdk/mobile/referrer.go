// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Package mobile parses an install referrer or a deep-link query into a click id.
// Android reads the Play Install Referrer. iOS reads the universal-link query.
// There is no device fingerprint.
package mobile

import (
	"net/url"
	"strings"
	"time"
)

const ttl = 30 * 24 * time.Hour

// Click is a stored referral.
type Click struct {
	ID        string
	ExpiresAt time.Time
}

// Parse extracts aff_click from a Play install referrer or a URL.
// The Play referrer is a query string such as "aff_click=atc_abc".
func Parse(raw string, now time.Time) (Click, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Click{}, false
	}
	values, err := url.ParseQuery(raw)
	if err != nil || values.Get("aff_click") == "" {
		if u, uErr := url.Parse(raw); uErr == nil {
			values = u.Query()
		}
	}
	id := values.Get("aff_click")
	if id == "" {
		return Click{}, false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return Click{ID: id, ExpiresAt: now.Add(ttl)}, true
}

// Fresh reports whether the stored click is still inside the 30-day window.
func Fresh(c Click, now time.Time) bool {
	return c.ID != "" && now.Before(c.ExpiresAt)
}
