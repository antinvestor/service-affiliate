// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package mobile

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseInstallReferrerAndDeepLink(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		raw  string
		id   string
	}{
		{"play referrer", "aff_click=atc_abc&utm_source=share", "atc_abc"},
		{"universal link", "https://stawicv.com/join?aff_click=atc_xyz", "atc_xyz"},
		{"missing", "utm_source=share", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Parse(tc.raw, now)
			if tc.id == "" {
				require.False(t, ok)
				return
			}
			require.True(t, ok)
			require.Equal(t, tc.id, got.ID)
			require.True(t, Fresh(got, now.Add(29*24*time.Hour)))
			require.False(t, Fresh(got, now.Add(31*24*time.Hour)))
		})
	}
}
