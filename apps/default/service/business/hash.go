// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/url"
	"strings"
)

func (e *Engine) key() []byte {
	if len(e.HMACKey) > 0 {
		return e.HMACKey
	}
	return []byte("affiliate-dev-hmac")
}

func (e *Engine) mac(parts ...string) string {
	m := hmac.New(sha256.New, e.key())
	_, _ = m.Write([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(m.Sum(nil))
}

func (e *Engine) alias(affiliateID, profileID string) string {
	return "R-" + strings.ToUpper(e.mac(affiliateID, profileID)[:4])
}

func ipNetString(ip string) string {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return ""
	}
	if v4 := parsed.To4(); v4 != nil {
		return strings.Join([]string{
			itoa(int(v4[0])), itoa(int(v4[1])), itoa(int(v4[2])), "0",
		}, ".")
	}
	if len(parsed) >= 6 {
		return hex.EncodeToString(parsed[:6])
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func uaClass(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "bot"), strings.Contains(u, "spider"),
		strings.Contains(u, "headless"), strings.Contains(u, "crawler"):
		return "bot"
	case strings.Contains(u, "mobile"), strings.Contains(u, "android"), strings.Contains(u, "iphone"):
		return "mobile"
	default:
		return "desktop"
	}
}

func hostOf(raw string) string {
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func canonical(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func chainHash(prev string, body string) string {
	sum := sha256.Sum256([]byte(prev + body))
	return hex.EncodeToString(sum[:])
}

func inputsHash(fields map[string]string) string {
	sum := sha256.Sum256([]byte(canonical(fields)))
	return hex.EncodeToString(sum[:])
}

func ledgerRef(prefix, id string) string {
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteByte('-')
	for _, r := range strings.ToLower(id) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = s[:40]
	}
	for len(s) < 3 {
		s += "x"
	}
	return s
}

func normRoute(route string) string {
	switch strings.ToLower(strings.TrimSpace(route)) {
	case "card", "visa", "mastercard", "stripe":
		return "card"
	case "bank", "rtgs", "eft", "ach":
		return "bank"
	case "", "mobile_money", "momo", "mtn", "mpesa", "airtel":
		if route == "" {
			return "card"
		}
		return "mobile_money"
	default:
		return strings.ToLower(route)
	}
}

func last4(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 4 {
		return s
	}
	return s[len(s)-4:]
}
