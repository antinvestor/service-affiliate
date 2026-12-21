// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package money

import (
	"testing"

	"github.com/pitabwire/util/decimalx"
	"github.com/stretchr/testify/require"
)

func TestRoundHalfEven(t *testing.T) {
	cases := []struct {
		in, currency, want string
	}{
		{"6.125", "USD", "6.12"},
		{"6.135", "USD", "6.14"},
		{"2.5", "UGX", "2"},
		{"3.5", "UGX", "4"},
		{"10000", "UGX", "10000"},
		{"12.25", "USD", "12.25"},
	}
	for _, tc := range cases {
		t.Run(tc.in+"_"+tc.currency, func(t *testing.T) {
			got := RoundHalfEven(Must(tc.in), tc.currency)
			require.Equal(t, tc.want, got.String(), "half-even rounding")
		})
	}
}

func TestSharePartialRefund(t *testing.T) {
	// 50% of USD 12.25 is 6.125, which half-even rounds to 6.12.
	got := Share(Must("12.25"), Must("24.50"), Must("49.00"), "USD")
	require.True(t, got.Equal(Must("6.12")), "got %s", got.String())
	remainder := Must("12.25").Sub(got)
	require.True(t, remainder.Equal(decimalxMust("6.13")))
}

func TestPercentOfNet(t *testing.T) {
	got, err := Percent(Must("50000"), "20", "UGX")
	require.NoError(t, err)
	require.Equal(t, "10000", got.String())
	rec, err := Percent(Must("49"), "25", "USD")
	require.NoError(t, err)
	require.Equal(t, "12.25", rec.String())
}

func decimalxMust(s string) decimalx.Decimal { return Must(s) }
