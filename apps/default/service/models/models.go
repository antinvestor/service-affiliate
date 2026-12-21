// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Models embed frame data.BaseModel. Money is a decimal plus an ISO currency.
package models

import (
	"time"

	"github.com/pitabwire/frame/v3/data"
	"github.com/pitabwire/util/decimalx"
)

const (
	KindIndividual = "individual"
	KindBusiness   = "business"

	TierT0 = "T0"
	TierT1 = "T1"
	TierT2 = "T2"
	TierT3 = "T3"

	AffiliateApplied   = "applied"
	AffiliateActive    = "active"
	AffiliateSuspended = "suspended"
	AffiliateClosed    = "closed"

	KYCUnverified = "unverified"
	KYCVerified   = "verified"

	AttrActive     = "active"
	AttrSuperseded = "superseded"
	AttrExpired    = "expired"
	AttrVoided     = "voided"

	StatePending  = "pending"
	StateHeld     = "held"
	StateRejected = "rejected"
	StatePayable  = "payable"
	StateInPayout = "in_payout"
	StatePaid     = "paid"
	StateReversed = "reversed"

	PayoutCreated   = "created"
	PayoutSubmitted = "submitted"
	PayoutPaid      = "paid"
	PayoutFailed    = "failed"
	PayoutReturned  = "returned"
	PayoutReview    = "review"

	LineCommission = "commission"
	LineReversal   = "reversal"
	LineRemainder  = "remainder"
	LineAdjustment = "adjustment"

	OutcomeAllow    = "allow"
	OutcomeHold     = "hold"
	OutcomeReject   = "reject"
	OutcomeClawback = "clawback"

	ReviewOpen     = "open"
	ReviewApproved = "approved"
	ReviewRejected = "rejected"

	DisputeOpen     = "open"
	DisputeResolved = "resolved"
)

// Affiliate is one partner, individual or business, in a partition.
type Affiliate struct {
	data.BaseModel
	ProfileID        string `gorm:"type:varchar(50);not null"`
	Kind             string `gorm:"type:varchar(20);not null"`
	DisplayHandle    string `gorm:"type:varchar(80)"`
	OrganisationName string `gorm:"type:varchar(200)"`
	Tier             string `gorm:"type:varchar(8);not null"`
	State            string `gorm:"type:varchar(20);not null"`
	KYCState         string `gorm:"column:kyc_state;type:varchar(20);not null"`
	TaxResidency     string `gorm:"type:varchar(8)"`
	TIN              string `gorm:"column:tin;type:varchar(40)"`
	PayoutMethodID   string `gorm:"type:varchar(50)"`
	QualityScore     string `gorm:"type:varchar(20)"`
	FraudHold        bool   `gorm:"not null;default:false"`
	ContractHoldDays int    `gorm:"not null;default:0"`
	PaidLineCount    int    `gorm:"not null;default:0"`
}

func (Affiliate) TableName() string { return "affiliates" }

// Program is one product's attribution and plan container.
type Program struct {
	data.BaseModel
	Key                    string `gorm:"type:varchar(80);not null"`
	ProductKeys            string `gorm:"type:jsonb;not null"`
	AttributionModel       string `gorm:"type:varchar(40);not null"`
	TouchWindowDays        int    `gorm:"not null"`
	CouponOverrideDays     int    `gorm:"not null"`
	BillingDiscountEnabled bool   `gorm:"not null;default:false"`
	DestinationHosts       string `gorm:"type:jsonb;not null"`
	Markets                string `gorm:"type:jsonb;not null"`
	DefaultHoldJSON        string `gorm:"type:jsonb;not null"`
}

func (Program) TableName() string { return "programs" }

// PlanVersion is an immutable published plan.
type PlanVersion struct {
	data.BaseModel
	ProgramID    string    `gorm:"type:varchar(50);not null"`
	PlanKey      string    `gorm:"type:varchar(80);not null"`
	PlanVersion  int       `gorm:"column:plan_version;not null"`
	RulesJSON    string    `gorm:"type:jsonb;not null"`
	RulesSHA256  string    `gorm:"type:varchar(64);not null"`
	PublishedAt  time.Time `gorm:"not null"`
	Product      string    `gorm:"type:varchar(80)"`
	BillingPlans string    `gorm:"type:jsonb;not null"`
	HoldJSON     string    `gorm:"type:jsonb;not null"`
}

func (PlanVersion) TableName() string { return "plan_versions" }

// ConversionType is a fact a program accepts.
type ConversionType struct {
	data.BaseModel
	ProgramID string `gorm:"type:varchar(50);not null"`
	Key       string `gorm:"type:varchar(80);not null"`
	Kind      string `gorm:"type:varchar(20);not null"`
	Source    string `gorm:"type:varchar(40)"`
}

func (ConversionType) TableName() string { return "conversion_types" }

// Link is a tracking link owned by this service, not the redirect service.
type Link struct {
	data.BaseModel
	AffiliateID string `gorm:"type:varchar(50);not null"`
	ProgramID   string `gorm:"type:varchar(50);not null"`
	Code        string `gorm:"type:varchar(16);not null"`
	Destination string `gorm:"type:text;not null"`
	Campaign    string `gorm:"type:varchar(120)"`
	SubID       string `gorm:"type:varchar(80)"`
	State       string `gorm:"type:varchar(20);not null"`
}

func (Link) TableName() string { return "links" }

// Code is a typed referral code. Billing discounts stay off unless the program opts in.
type Code struct {
	data.BaseModel
	AffiliateID       string `gorm:"type:varchar(50);not null"`
	ProgramID         string `gorm:"type:varchar(50);not null"`
	Code              string `gorm:"type:varchar(40);not null"`
	BillingDiscountID string `gorm:"type:varchar(80)"`
}

func (Code) TableName() string { return "codes" }

// Touch is one click. Raw IPs are never stored.
type Touch struct {
	data.BaseModel
	ClickID      string `gorm:"type:varchar(40);not null"`
	LinkID       string `gorm:"type:varchar(50)"`
	CodeID       string `gorm:"type:varchar(50)"`
	AffiliateID  string `gorm:"type:varchar(50);not null"`
	ProgramID    string `gorm:"type:varchar(50);not null"`
	IPHash       string `gorm:"type:varchar(64)"`
	IPNetHash    string `gorm:"type:varchar(64)"`
	UAHash       string `gorm:"type:varchar(64)"`
	UAClass      string `gorm:"type:varchar(20)"`
	DeviceID     string `gorm:"type:varchar(80)"`
	ReferrerHost string `gorm:"type:varchar(200)"`
	Country      string `gorm:"type:varchar(8)"`
	IsBot        bool   `gorm:"not null;default:false"`
	Rejected     bool   `gorm:"not null;default:false"`
	RejectRule   string `gorm:"type:varchar(16)"`
	Throttled    bool   `gorm:"not null;default:false"`
	BeaconAt     *time.Time
	LandedAt     time.Time `gorm:"not null"`
	ProfileID    string    `gorm:"type:varchar(50)"`
	SubID        string    `gorm:"type:varchar(80)"`
}

func (Touch) TableName() string { return "touches" }

// Attribution freezes credit for one subject in one program.
type Attribution struct {
	data.BaseModel
	SubjectProfileID string    `gorm:"type:varchar(80);not null"`
	ProgramID        string    `gorm:"type:varchar(50);not null"`
	AffiliateID      string    `gorm:"type:varchar(50);not null"`
	TouchID          string    `gorm:"type:varchar(50)"`
	Model            string    `gorm:"type:varchar(40);not null"`
	RuleVersion      string    `gorm:"type:varchar(40)"`
	State            string    `gorm:"type:varchar(20);not null"`
	SupersedesID     string    `gorm:"type:varchar(50)"`
	FrozenAt         time.Time `gorm:"not null"`
	EarningUntil     *time.Time
	EmailHash        string `gorm:"type:varchar(64)"`
	PhoneHash        string `gorm:"type:varchar(64)"`
	DeviceID         string `gorm:"type:varchar(80)"`
	IPNetHash        string `gorm:"type:varchar(64)"`
	Country          string `gorm:"type:varchar(8)"`
	ReferralAlias    string `gorm:"type:varchar(16)"`
}

func (Attribution) TableName() string { return "attributions" }

// Conversion is one idempotent fact.
type Conversion struct {
	data.BaseModel
	IdempotencyKey     string           `gorm:"type:varchar(200);not null"`
	Source             string           `gorm:"type:varchar(40)"`
	Product            string           `gorm:"type:varchar(80)"`
	ConversionType     string           `gorm:"type:varchar(80);not null"`
	Kind               string           `gorm:"type:varchar(20);not null"`
	SubjectProfileID   string           `gorm:"type:varchar(80)"`
	AttributionID      string           `gorm:"type:varchar(50)"`
	Amount             decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Tax                decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Currency           string           `gorm:"type:varchar(8)"`
	SubscriptionID     string           `gorm:"type:varchar(80)"`
	ReversesConversion string           `gorm:"type:varchar(50)"`
	ReversalReason     string           `gorm:"type:varchar(20)"`
	OccurredAt         time.Time        `gorm:"not null"`
	EvidenceRefs       string           `gorm:"type:jsonb;not null"`
	Attributes         string           `gorm:"type:jsonb;not null"`
	PaymentRoute       string           `gorm:"type:varchar(40)"`
	BillingPlan        string           `gorm:"type:varchar(80)"`
}

func (Conversion) TableName() string { return "conversions" }

// CommissionLine is the row payouts and the dashboard both read.
type CommissionLine struct {
	data.BaseModel
	ConversionID   string           `gorm:"type:varchar(50);not null"`
	AttributionID  string           `gorm:"type:varchar(50)"`
	AffiliateID    string           `gorm:"type:varchar(50);not null"`
	PlanVersionID  string           `gorm:"type:varchar(50)"`
	RuleID         string           `gorm:"type:varchar(80);not null"`
	CycleNo        int              `gorm:"not null"`
	Kind           string           `gorm:"type:varchar(20);not null"`
	BaseAmount     decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Rate           string           `gorm:"type:varchar(20)"`
	Amount         decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Currency       string           `gorm:"type:varchar(8);not null"`
	ReversesLineID string           `gorm:"type:varchar(50)"`
	State          string           `gorm:"type:varchar(20);not null"`
	StateChangedAt time.Time        `gorm:"not null"`
	HoldUntil      *time.Time
	HoldReason     string `gorm:"type:varchar(80)"`
	GateDeadline   *time.Time
	RiskScore      int    `gorm:"not null;default:0"`
	OpenFraudFlags int    `gorm:"not null;default:0"`
	PayoutItemID   string `gorm:"type:varchar(50)"`
	LedgerTxID     string `gorm:"type:varchar(40)"`
	Product        string `gorm:"type:varchar(80)"`
	PaymentRoute   string `gorm:"type:varchar(40)"`
	ConversionType string `gorm:"type:varchar(80)"`
	ReferralAlias  string `gorm:"type:varchar(16)"`
}

func (CommissionLine) TableName() string { return "commission_lines" }

// FraudDecision stores one fired rule with its version and hashed inputs.
type FraudDecision struct {
	data.BaseModel
	SubjectType string `gorm:"type:varchar(40);not null"`
	SubjectID   string `gorm:"type:varchar(50);not null"`
	RuleID      string `gorm:"type:varchar(16);not null"`
	RuleVersion string `gorm:"type:varchar(20);not null"`
	Outcome     string `gorm:"type:varchar(20);not null"`
	ScoreDelta  int    `gorm:"not null"`
	InputsJSON  string `gorm:"type:jsonb;not null"`
	Reason      string `gorm:"type:varchar(300);not null"`
	DecidedBy   string `gorm:"type:varchar(50);not null"`
}

func (FraudDecision) TableName() string { return "fraud_decisions" }

// ReviewItem is the manual queue.
type ReviewItem struct {
	data.BaseModel
	SubjectID string `gorm:"type:varchar(50);not null"`
	Reason    string `gorm:"type:varchar(300)"`
	State     string `gorm:"type:varchar(20);not null"`
	Assignee  string `gorm:"type:varchar(50)"`
	DecidedAt *time.Time
	Decision  string `gorm:"type:varchar(20)"`
	Note      string `gorm:"type:text"`
}

func (ReviewItem) TableName() string { return "review_items" }

// PayoutBatch is one period and currency.
type PayoutBatch struct {
	data.BaseModel
	PeriodKey string           `gorm:"type:varchar(20);not null"`
	Currency  string           `gorm:"type:varchar(8);not null"`
	State     string           `gorm:"type:varchar(20);not null"`
	Total     decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
}

func (PayoutBatch) TableName() string { return "payout_batches" }

// PayoutItem is one affiliate inside a batch.
type PayoutItem struct {
	data.BaseModel
	BatchID         string           `gorm:"type:varchar(50);not null"`
	AffiliateID     string           `gorm:"type:varchar(50);not null"`
	Gross           decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Withholding     decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Net             decimalx.Decimal `gorm:"type:numeric(29,9);not null"`
	Currency        string           `gorm:"type:varchar(8);not null"`
	Route           string           `gorm:"type:varchar(40)"`
	PaymentID       string           `gorm:"type:varchar(80)"`
	ProviderRef     string           `gorm:"type:varchar(80)"`
	State           string           `gorm:"type:varchar(20);not null"`
	LedgerTxID      string           `gorm:"type:varchar(40)"`
	WithholdingRate string           `gorm:"type:varchar(20)"`
	CertificateNo   string           `gorm:"type:varchar(40)"`
}

func (PayoutItem) TableName() string { return "payout_items" }

// PayoutMethod is where an affiliate is paid. The account number is stored hashed plus a masked tail.
type PayoutMethod struct {
	data.BaseModel
	AffiliateID   string `gorm:"type:varchar(50);not null"`
	Route         string `gorm:"type:varchar(40);not null"`
	RecipientName string `gorm:"type:varchar(200);not null"`
	AccountHash   string `gorm:"type:varchar(64);not null"`
	AccountLast4  string `gorm:"type:varchar(8)"`
	Currency      string `gorm:"type:varchar(8)"`
}

func (PayoutMethod) TableName() string { return "payout_methods" }

// Dispute is an affiliate appeal.
type Dispute struct {
	data.BaseModel
	AffiliateID      string `gorm:"type:varchar(50);not null"`
	SubjectID        string `gorm:"type:varchar(50);not null"`
	Reason           string `gorm:"type:text"`
	State            string `gorm:"type:varchar(20);not null"`
	Resolution       string `gorm:"type:text"`
	ResolutionLineID string `gorm:"type:varchar(50)"`
}

func (Dispute) TableName() string { return "disputes" }

// EvidenceEvent is one append-only hash-chain row.
type EvidenceEvent struct {
	data.BaseModel
	AffiliateID string    `gorm:"type:varchar(50);not null"`
	Seq         int64     `gorm:"not null"`
	PrevHash    string    `gorm:"type:varchar(64);not null"`
	Hash        string    `gorm:"type:varchar(64);not null"`
	Kind        string    `gorm:"type:varchar(40);not null"`
	RefID       string    `gorm:"type:varchar(50)"`
	Body        string    `gorm:"type:text;not null"`
	OccurredAt  time.Time `gorm:"not null"`
}

func (EvidenceEvent) TableName() string { return "evidence_events" }

// EvidenceSeal is one day's Merkle root for a partition.
type EvidenceSeal struct {
	data.BaseModel
	Day        string `gorm:"type:varchar(10);not null"`
	MerkleRoot string `gorm:"type:varchar(64);not null"`
	Count      int    `gorm:"not null"`
}

func (EvidenceSeal) TableName() string { return "evidence_seals" }

// WithholdingRate is config. An empty table means no withholding. No rate is hard-coded.
type WithholdingRate struct {
	data.BaseModel
	Country   string `gorm:"type:varchar(8);not null"`
	Residency string `gorm:"type:varchar(20);not null"`
	Rate      string `gorm:"type:varchar(20);not null"`
}

func (WithholdingRate) TableName() string { return "withholding_rates" }

// SubscriptionWatch remembers lifecycle so recurring rules can stop.
type SubscriptionWatch struct {
	data.BaseModel
	SubscriptionID string `gorm:"type:varchar(80);not null"`
	ProfileID      string `gorm:"type:varchar(80)"`
	PlanID         string `gorm:"type:varchar(80)"`
	State          string `gorm:"type:varchar(40)"`
	LastEvent      string `gorm:"type:varchar(40)"`
	Cancelled      bool   `gorm:"not null;default:false"`
}

func (SubscriptionWatch) TableName() string { return "subscription_watches" }

// ErasureRequest tombstones a subject without rewriting money hashes.
type ErasureRequest struct {
	data.BaseModel
	ProfileID string `gorm:"type:varchar(80);not null"`
	Done      bool   `gorm:"not null;default:false"`
}

func (ErasureRequest) TableName() string { return "erasure_requests" }

// All is the AutoMigrate list. Partial unique indexes live in SQL only.
func All() []any {
	return []any{
		&Affiliate{}, &Program{}, &PlanVersion{}, &ConversionType{},
		&Link{}, &Code{}, &Touch{}, &Attribution{}, &Conversion{},
		&CommissionLine{}, &FraudDecision{}, &ReviewItem{},
		&PayoutBatch{}, &PayoutItem{}, &PayoutMethod{}, &Dispute{},
		&EvidenceEvent{}, &EvidenceSeal{}, &WithholdingRate{},
		&SubscriptionWatch{}, &ErasureRequest{},
	}
}
