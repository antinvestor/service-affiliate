// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"time"

	"github.com/pitabwire/util/decimalx"

	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

// Holds are the service defaults when a plan does not set hold_days.
// Card is 30 days. Mobile money and bank are 7. Plans may override.
type Holds struct {
	Card        int
	MobileMoney int
	Bank        int
	Bounty      int
}

func (h Holds) For(route string) int {
	switch route {
	case "card":
		if h.Card > 0 {
			return h.Card
		}
		return 30
	case "bank":
		if h.Bank > 0 {
			return h.Bank
		}
		return 7
	case "bounty":
		if h.Bounty > 0 {
			return h.Bounty
		}
		return 14
	default:
		if h.MobileMoney > 0 {
			return h.MobileMoney
		}
		return 7
	}
}

// Engine decides commissions. Now is injectable so tests can walk a calendar.
type Engine struct {
	Store      *repository.Store
	Now        func() time.Time
	Holds      Holds
	Fraud      FraudConfig
	Profiles   Profiles
	Ledger     Ledger
	Payer      Payer
	Events     Publisher
	PublicBase string
	HMACKey    []byte
	Thresholds map[string]decimalx.Decimal
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

func (e *Engine) profiles() Profiles {
	if e.Profiles == nil {
		return nopProfiles{}
	}
	return e.Profiles
}

// Profiles is the profile-service view used for KYC and self-referral.
type Profiles interface {
	KYC(ctx context.Context, profileID string) (status, legalName string, err error)
	MergedWith(ctx context.Context, a, b string) (bool, error)
	Session(ctx context.Context, profileID string) (deviceID, ipNetHash, uaHash string, err error)
}

type nopProfiles struct{}

func (nopProfiles) KYC(context.Context, string) (string, string, error) {
	return "unverified", "", nil
}
func (nopProfiles) MergedWith(context.Context, string, string) (bool, error) { return false, nil }
func (nopProfiles) Session(context.Context, string) (string, string, string, error) {
	return "", "", "", nil
}

// Ledger posts a balanced pair. A repeat of the same id is success.
type Ledger interface {
	Post(ctx context.Context, id, currency, debitAccount, creditAccount, amount string) error
}

// Payer sends a payout and reports its status.
type Payer interface {
	Send(ctx context.Context, in PayoutSend) (paymentID string, err error)
	Status(ctx context.Context, paymentID string) (state, providerRef string, err error)
}

// PayoutSend is the payment-service Send behind the KYC gate.
type PayoutSend struct {
	ReferenceID   string
	BatchID       string
	Route         string
	Currency      string
	Amount        string
	RecipientName string
	AccountHash   string
}

// Publisher emits affiliate.* events. Nil is silent.
type Publisher interface {
	Publish(ctx context.Context, name string, payload any) error
}

func (e *Engine) publish(ctx context.Context, name string, payload any) {
	if e.Events == nil || ctx.Err() != nil {
		return
	}
	_ = e.Events.Publish(ctx, name, payload)
}

// Ref points at evidence in another system.
type Ref struct {
	System string
	Ref    string
}

// Event is the canonical conversion fact.
type Event struct {
	IdempotencyKey   string
	Source           string
	Product          string
	ProgramKey       string
	PartitionID      string
	TenantID         string
	SubjectProfileID string
	ConversionType   string
	Kind             string
	Amount           decimalx.Decimal
	Tax              decimalx.Decimal
	Currency         string
	OccurredAt       time.Time
	SubscriptionID   string
	ReversesKey      string
	ReversalReason   string
	Coupon           string
	ClickID          string
	Evidence         []Ref
	PaymentRoute     string
	BillingPlan      string
	Country          string
	Instrument       string
}

// AcceptResult is the outcome of RecordConversion.
type AcceptResult struct {
	ConversionID string
	Duplicate    bool
	Lines        int
}

// TouchIn is a click observed by the edge or aff.js.
type TouchIn struct {
	ProgramKey string
	Code       string
	ClickID    string
	Beacon     bool
	LandingURL string
	Referrer   string
	Country    string
	Partition  string
	Tenant     string
	ProfileID  string
	IP         string
	UserAgent  string
	DeviceID   string
}

// TouchOut is what the edge and the snippet store.
type TouchOut struct {
	ClickID      string
	Attributable bool
	Bot          bool
	RejectedRule string
}

// AttachIn freezes attribution.
type AttachIn struct {
	ProgramKey  string
	ProfileID   string
	ClickID     string
	Coupon      string
	Partition   string
	Tenant      string
	DeviceID    string
	Country     string
	EmailDomain string
	EmailHash   string
	PhoneHash   string
}

// AttachOut is the frozen (or refused) attribution.
type AttachOut struct {
	AttributionID string
	State         string
	Model         string
	AffiliateID   string
	Credited      bool
}
