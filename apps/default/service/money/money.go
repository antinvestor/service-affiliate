// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package money

import (
	"fmt"
	"strings"

	commonv1 "buf.build/gen/go/antinvestor/common/protocolbuffers/go/common/v1"
	"github.com/cockroachdb/apd/v3"
	"github.com/pitabwire/util/decimalx"
)

// zeroDecimal currencies have no minor unit. Unknown codes use 2.
var zeroDecimal = map[string]struct{}{
	"BIF": {}, "CLP": {}, "DJF": {}, "GNF": {}, "ISK": {}, "JPY": {},
	"KMF": {}, "KRW": {}, "PYG": {}, "RWF": {}, "UGX": {}, "VND": {},
	"VUV": {}, "XAF": {}, "XOF": {}, "XPF": {},
}

// Scale is the number of digits after the decimal point for an ISO currency.
func Scale(currency string) int32 {
	if _, ok := zeroDecimal[strings.ToUpper(currency)]; ok {
		return 0
	}
	return 2
}

// Must parses s or panics. Tests and embedded config only.
func Must(s string) decimalx.Decimal {
	d, err := decimalx.NewFromString(s)
	if err != nil {
		panic(err)
	}
	return d
}

// Parse parses a decimal string.
func Parse(s string) (decimalx.Decimal, error) {
	d, err := decimalx.NewFromString(strings.TrimSpace(s))
	if err != nil {
		return decimalx.Zero(), fmt.Errorf("parse money %q: %w", s, err)
	}
	return d, nil
}

// RoundHalfEven quantizes v to the currency's minor unit with banker's rounding.
func RoundHalfEven(v decimalx.Decimal, currency string) decimalx.Decimal {
	return round(v, Scale(currency))
}

func round(v decimalx.Decimal, places int32) decimalx.Decimal {
	ctx := apd.BaseContext.WithPrecision(40)
	ctx.Rounding = apd.RoundHalfEven
	out := new(apd.Decimal)
	if _, err := ctx.Quantize(out, v.Inner(), -places); err != nil {
		return decimalx.Zero()
	}
	parsed, err := decimalx.NewFromString(out.Text('f'))
	if err != nil {
		return decimalx.Zero()
	}
	return parsed
}

// Percent returns round(base * percent / 100).
func Percent(base decimalx.Decimal, percent string, currency string) (decimalx.Decimal, error) {
	p, err := Parse(percent)
	if err != nil {
		return decimalx.Zero(), err
	}
	hundred := Must("100")
	return RoundHalfEven(base.Mul(p).Div(hundred), currency), nil
}

// Share returns round(amount * part / whole) with half-even rounding.
func Share(amount, part, whole decimalx.Decimal, currency string) decimalx.Decimal {
	if whole.IsZero() {
		return decimalx.Zero()
	}
	return RoundHalfEven(amount.Mul(part).Div(whole), currency)
}

// Proto converts a decimal into common.v1.Money.
func Proto(v decimalx.Decimal, currency string) *commonv1.Money {
	rounded := RoundHalfEven(v, currency)
	neg := rounded.IsNegative()
	abs := rounded.Abs()
	places := Scale(currency)
	minor := abs.ToMinorUnits(places)
	pow := int64(1)
	for i := int32(0); i < places; i++ {
		pow *= 10
	}
	var units int64
	var frac int64
	if pow == 1 {
		units = minor
	} else {
		units = minor / pow
		frac = minor % pow
	}
	nanos := int32(frac * (1_000_000_000 / pow))
	if neg {
		units = -units
		nanos = -nanos
	}
	return &commonv1.Money{CurrencyCode: strings.ToUpper(currency), Units: units, Nanos: nanos}
}

// FromProto converts common.v1.Money into a decimal.
func FromProto(m *commonv1.Money) decimalx.Decimal {
	if m == nil {
		return decimalx.Zero()
	}
	units := decimalx.NewFromInt64(m.GetUnits())
	nanos := decimalx.NewFromInt64(int64(m.GetNanos()))
	billion := Must("1000000000")
	return units.Add(nanos.Div(billion))
}
