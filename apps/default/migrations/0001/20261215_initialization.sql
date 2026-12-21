CREATE TABLE IF NOT EXISTS affiliates (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    profile_id varchar(50) NOT NULL,
    kind varchar(20) NOT NULL,
    display_handle varchar(80) NOT NULL DEFAULT '',
    organisation_name varchar(200) NOT NULL DEFAULT '',
    tier varchar(8) NOT NULL,
    state varchar(20) NOT NULL,
    kyc_state varchar(20) NOT NULL,
    tax_residency varchar(8) NOT NULL DEFAULT '',
    tin varchar(40) NOT NULL DEFAULT '',
    payout_method_id varchar(50) NOT NULL DEFAULT '',
    quality_score varchar(20) NOT NULL DEFAULT '',
    fraud_hold boolean NOT NULL DEFAULT false,
    contract_hold_days integer NOT NULL DEFAULT 0,
    paid_line_count integer NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_affiliates_profile ON affiliates (partition_id, profile_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_affiliates_state ON affiliates (state);

CREATE TABLE IF NOT EXISTS programs (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    key varchar(80) NOT NULL,
    product_keys jsonb NOT NULL DEFAULT '[]',
    attribution_model varchar(40) NOT NULL,
    touch_window_days integer NOT NULL,
    coupon_override_days integer NOT NULL,
    billing_discount_enabled boolean NOT NULL DEFAULT false,
    destination_hosts jsonb NOT NULL DEFAULT '[]',
    markets jsonb NOT NULL DEFAULT '[]',
    default_hold_json jsonb NOT NULL DEFAULT '{}'
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_programs_key ON programs (partition_id, key) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS plan_versions (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    program_id varchar(50) NOT NULL,
    plan_key varchar(80) NOT NULL,
    plan_version integer NOT NULL,
    rules_json jsonb NOT NULL,
    rules_sha256 varchar(64) NOT NULL,
    published_at timestamptz NOT NULL,
    product varchar(80) NOT NULL DEFAULT '',
    billing_plans jsonb NOT NULL DEFAULT '[]',
    hold_json jsonb NOT NULL DEFAULT '{}'
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_versions ON plan_versions (program_id, plan_key, plan_version) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS conversion_types (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    program_id varchar(50) NOT NULL,
    key varchar(80) NOT NULL,
    kind varchar(20) NOT NULL,
    source varchar(40) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_conversion_types ON conversion_types (program_id, key) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS links (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    affiliate_id varchar(50) NOT NULL,
    program_id varchar(50) NOT NULL,
    code varchar(16) NOT NULL,
    destination text NOT NULL,
    campaign varchar(120) NOT NULL DEFAULT '',
    sub_id varchar(80) NOT NULL DEFAULT '',
    state varchar(20) NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_links_code ON links (code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_links_affiliate ON links (affiliate_id);

CREATE TABLE IF NOT EXISTS codes (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    affiliate_id varchar(50) NOT NULL,
    program_id varchar(50) NOT NULL,
    code varchar(40) NOT NULL,
    billing_discount_id varchar(80) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_codes_lower ON codes (partition_id, lower(code)) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS touches (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    click_id varchar(40) NOT NULL,
    link_id varchar(50) NOT NULL DEFAULT '',
    code_id varchar(50) NOT NULL DEFAULT '',
    affiliate_id varchar(50) NOT NULL,
    program_id varchar(50) NOT NULL,
    ip_hash varchar(64) NOT NULL DEFAULT '',
    ip_net_hash varchar(64) NOT NULL DEFAULT '',
    ua_hash varchar(64) NOT NULL DEFAULT '',
    ua_class varchar(20) NOT NULL DEFAULT '',
    device_id varchar(80) NOT NULL DEFAULT '',
    referrer_host varchar(200) NOT NULL DEFAULT '',
    country varchar(8) NOT NULL DEFAULT '',
    is_bot boolean NOT NULL DEFAULT false,
    rejected boolean NOT NULL DEFAULT false,
    reject_rule varchar(16) NOT NULL DEFAULT '',
    throttled boolean NOT NULL DEFAULT false,
    beacon_at timestamptz,
    landed_at timestamptz NOT NULL,
    profile_id varchar(50) NOT NULL DEFAULT '',
    sub_id varchar(80) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_touches_click ON touches (click_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_touches_affiliate_landed ON touches (affiliate_id, landed_at);
CREATE INDEX IF NOT EXISTS idx_touches_net ON touches (ip_net_hash, landed_at);

CREATE TABLE IF NOT EXISTS attributions (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    subject_profile_id varchar(80) NOT NULL,
    program_id varchar(50) NOT NULL,
    affiliate_id varchar(50) NOT NULL,
    touch_id varchar(50) NOT NULL DEFAULT '',
    model varchar(40) NOT NULL,
    rule_version varchar(40) NOT NULL DEFAULT '',
    state varchar(20) NOT NULL,
    supersedes_id varchar(50) NOT NULL DEFAULT '',
    frozen_at timestamptz NOT NULL,
    earning_until timestamptz,
    email_hash varchar(64) NOT NULL DEFAULT '',
    phone_hash varchar(64) NOT NULL DEFAULT '',
    device_id varchar(80) NOT NULL DEFAULT '',
    ip_net_hash varchar(64) NOT NULL DEFAULT '',
    country varchar(8) NOT NULL DEFAULT '',
    referral_alias varchar(16) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_attributions_active ON attributions (program_id, subject_profile_id) WHERE state = 'active' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_attributions_supersedes ON attributions (supersedes_id) WHERE supersedes_id <> '' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS conversions (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    idempotency_key varchar(200) NOT NULL,
    source varchar(40) NOT NULL DEFAULT '',
    product varchar(80) NOT NULL DEFAULT '',
    conversion_type varchar(80) NOT NULL,
    kind varchar(20) NOT NULL,
    subject_profile_id varchar(80) NOT NULL DEFAULT '',
    attribution_id varchar(50) NOT NULL DEFAULT '',
    amount numeric(29,9) NOT NULL DEFAULT 0,
    tax numeric(29,9) NOT NULL DEFAULT 0,
    currency varchar(8) NOT NULL DEFAULT '',
    subscription_id varchar(80) NOT NULL DEFAULT '',
    reverses_conversion varchar(50) NOT NULL DEFAULT '',
    reversal_reason varchar(20) NOT NULL DEFAULT '',
    occurred_at timestamptz NOT NULL,
    evidence_refs jsonb NOT NULL DEFAULT '[]',
    attributes jsonb NOT NULL DEFAULT '{}',
    payment_route varchar(40) NOT NULL DEFAULT '',
    billing_plan varchar(80) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_conversions_key ON conversions (partition_id, idempotency_key) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_conversions_attr ON conversions (attribution_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_conversions_sub ON conversions (subscription_id);

CREATE TABLE IF NOT EXISTS commission_lines (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    conversion_id varchar(50) NOT NULL,
    attribution_id varchar(50) NOT NULL DEFAULT '',
    affiliate_id varchar(50) NOT NULL,
    plan_version_id varchar(50) NOT NULL DEFAULT '',
    rule_id varchar(80) NOT NULL,
    cycle_no integer NOT NULL,
    kind varchar(20) NOT NULL,
    base_amount numeric(29,9) NOT NULL DEFAULT 0,
    rate varchar(20) NOT NULL DEFAULT '',
    amount numeric(29,9) NOT NULL DEFAULT 0,
    currency varchar(8) NOT NULL,
    reverses_line_id varchar(50) NOT NULL DEFAULT '',
    state varchar(20) NOT NULL,
    state_changed_at timestamptz NOT NULL,
    hold_until timestamptz,
    hold_reason varchar(80) NOT NULL DEFAULT '',
    gate_deadline timestamptz,
    risk_score integer NOT NULL DEFAULT 0,
    open_fraud_flags integer NOT NULL DEFAULT 0,
    payout_item_id varchar(50) NOT NULL DEFAULT '',
    ledger_tx_id varchar(40) NOT NULL DEFAULT '',
    product varchar(80) NOT NULL DEFAULT '',
    payment_route varchar(40) NOT NULL DEFAULT '',
    conversion_type varchar(80) NOT NULL DEFAULT '',
    referral_alias varchar(16) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_lines_conversion_rule ON commission_lines (conversion_id, rule_id) WHERE state <> 'reversed' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_lines_cycle ON commission_lines (attribution_id, rule_id, cycle_no) WHERE state <> 'reversed' AND attribution_id <> '' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_lines_reverses ON commission_lines (reverses_line_id) WHERE reverses_line_id <> '' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_lines_affiliate_state ON commission_lines (affiliate_id, state);

CREATE TABLE IF NOT EXISTS fraud_decisions (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    subject_type varchar(40) NOT NULL,
    subject_id varchar(50) NOT NULL,
    rule_id varchar(16) NOT NULL,
    rule_version varchar(20) NOT NULL,
    outcome varchar(20) NOT NULL,
    score_delta integer NOT NULL,
    inputs_json jsonb NOT NULL DEFAULT '{}',
    reason varchar(300) NOT NULL,
    decided_by varchar(50) NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_fraud_decision ON fraud_decisions (subject_id, rule_id, rule_version) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_fraud_outcome ON fraud_decisions (outcome);

CREATE TABLE IF NOT EXISTS review_items (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    subject_id varchar(50) NOT NULL,
    reason varchar(300) NOT NULL DEFAULT '',
    state varchar(20) NOT NULL,
    assignee varchar(50) NOT NULL DEFAULT '',
    decided_at timestamptz,
    decision varchar(20) NOT NULL DEFAULT '',
    note text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_review_open ON review_items (subject_id) WHERE state = 'open' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS payout_batches (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    period_key varchar(20) NOT NULL,
    currency varchar(8) NOT NULL,
    state varchar(20) NOT NULL,
    total numeric(29,9) NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_batch ON payout_batches (partition_id, period_key, currency) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS payout_items (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    batch_id varchar(50) NOT NULL,
    affiliate_id varchar(50) NOT NULL,
    gross numeric(29,9) NOT NULL DEFAULT 0,
    withholding numeric(29,9) NOT NULL DEFAULT 0,
    net numeric(29,9) NOT NULL DEFAULT 0,
    currency varchar(8) NOT NULL,
    route varchar(40) NOT NULL DEFAULT '',
    payment_id varchar(80) NOT NULL DEFAULT '',
    provider_ref varchar(80) NOT NULL DEFAULT '',
    state varchar(20) NOT NULL,
    ledger_tx_id varchar(40) NOT NULL DEFAULT '',
    withholding_rate varchar(20) NOT NULL DEFAULT '',
    certificate_no varchar(40) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_item_affiliate ON payout_items (batch_id, affiliate_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_item_payment ON payout_items (payment_id) WHERE payment_id <> '' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS payout_methods (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    affiliate_id varchar(50) NOT NULL,
    route varchar(40) NOT NULL,
    recipient_name varchar(200) NOT NULL,
    account_hash varchar(64) NOT NULL,
    account_last4 varchar(8) NOT NULL DEFAULT '',
    currency varchar(8) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS disputes (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    affiliate_id varchar(50) NOT NULL,
    subject_id varchar(50) NOT NULL,
    reason text NOT NULL DEFAULT '',
    state varchar(20) NOT NULL,
    resolution text NOT NULL DEFAULT '',
    resolution_line_id varchar(50) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_disputes_affiliate ON disputes (affiliate_id, state);

CREATE TABLE IF NOT EXISTS evidence_events (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    affiliate_id varchar(50) NOT NULL,
    seq bigint NOT NULL,
    prev_hash varchar(64) NOT NULL,
    hash varchar(64) NOT NULL,
    kind varchar(40) NOT NULL,
    ref_id varchar(50) NOT NULL DEFAULT '',
    body text NOT NULL,
    occurred_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_evidence_seq ON evidence_events (affiliate_id, seq) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_evidence_ref ON evidence_events (ref_id);

CREATE TABLE IF NOT EXISTS evidence_seals (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    day varchar(10) NOT NULL,
    merkle_root varchar(64) NOT NULL,
    count integer NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_evidence_seal ON evidence_seals (partition_id, day) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS withholding_rates (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    country varchar(8) NOT NULL,
    residency varchar(20) NOT NULL,
    rate varchar(20) NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_withholding ON withholding_rates (country, residency) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS subscription_watches (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    subscription_id varchar(80) NOT NULL,
    profile_id varchar(80) NOT NULL DEFAULT '',
    plan_id varchar(80) NOT NULL DEFAULT '',
    state varchar(40) NOT NULL DEFAULT '',
    last_event varchar(40) NOT NULL DEFAULT '',
    cancelled boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_subscription_watch ON subscription_watches (subscription_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS erasure_requests (
    id varchar(50) PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by varchar(50) NOT NULL DEFAULT '',
    modified_by varchar(50) NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 0,
    tenant_id varchar(50) NOT NULL DEFAULT '',
    partition_id varchar(50) NOT NULL DEFAULT '',
    access_id varchar(50) NOT NULL DEFAULT '',
    deleted_at timestamptz,
    profile_id varchar(80) NOT NULL,
    done boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_erasure_profile ON erasure_requests (partition_id, profile_id) WHERE deleted_at IS NULL;
