// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package config

import fconfig "github.com/pitabwire/frame/v3/config"

// AffiliateConfig is the process configuration. Holds and thresholds have
// defaults and no hard-coded tax rates.
type AffiliateConfig struct {
	fconfig.ConfigurationDefault

	PublicBaseURL string `env:"AFFILIATE_PUBLIC_BASE_URL" envDefault:"https://api.stawi.org"`
	HMACKey       string `env:"AFFILIATE_HMAC_KEY" envDefault:""`

	InvoicePaidURI     string `env:"BILLING_INVOICE_PAID_URI" envDefault:""`
	CreditNoteURI      string `env:"BILLING_CREDIT_NOTE_URI" envDefault:""`
	SubscriptionURI    string `env:"BILLING_SUBSCRIPTION_LIFECYCLE_URI" envDefault:""`
	AffiliateEventsURI string `env:"AFFILIATE_EVENTS_URI" envDefault:""`

	LedgerURL              string `env:"LEDGER_SERVICE_URI" envDefault:""`
	PaymentURL             string `env:"PAYMENT_SERVICE_URI" envDefault:""`
	ProfileURL             string `env:"PROFILE_SERVICE_URI" envDefault:""`
	NotificationServiceURI string `env:"NOTIFICATION_SERVICE_URI" envDefault:""`

	HoldCardDays        int `env:"AFFILIATE_HOLD_CARD_DAYS" envDefault:"30"`
	HoldMobileMoneyDays int `env:"AFFILIATE_HOLD_MOBILE_MONEY_DAYS" envDefault:"7"`
	HoldBankDays        int `env:"AFFILIATE_HOLD_BANK_DAYS" envDefault:"7"`
	HoldBountyDays      int `env:"AFFILIATE_HOLD_BOUNTY_DAYS" envDefault:"14"`

	ProgramsDir string `env:"AFFILIATE_PROGRAMS_DIR" envDefault:""`
}
