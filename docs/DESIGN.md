# Design notes and deviations

The source design is the Stawi affiliate service page (v0.1). This file records where the implementation chose a better or more accurate shape once the sibling services were read.

## Billing events

Checked `antinvestor/service-payment` main and its open pull requests on 15 Dec 2026. Open pull requests were dependency bumps only. `billing.invoice.paid` is still the point-to-point `InvoicePaid` payload (`invoice_id`, `source_type`, `currency`, `amount`, `tax`, `transacted_at`, tenancy, `outcome` of `paid` or `layaway_fee`). It does not yet carry `profile_id`, `subscription_id` or `plan_id`, and no credit-note event is published.

The consumer is an adapter (`apps/default/service/billing`) that decodes today's payload and the optional enrichment fields. A paid invoice without `profile_id` is stored and earns nothing until a profile is present. `subscription.lifecycle` is the existing billing struct (`event`, `subscription_id`, `profile_id`, `plan_id`, `invoice_id`, tenancy). Credit notes decode either `credit_note_id` or the row's `id`, with reasons `REFUND`, `CHARGEBACK`, `CANCEL`, `FRAUD`.

## Holds

The open question on card holds is resolved as service defaults, all configurable: card 30 days, mobile money 7 days, bank 7 days. Bounties default to 14 days. A published plan's `hold_days` override the defaults. The worked examples keep the design's plan values (mobile money 14, card 60) so those numbers stay reproducible. Tier T0 adds 14 days. Tier T2 halves the base.

## Other open questions

- KYC is the profile service `verification_status` property (`verified` promotes T0 to T1). Payouts also require the payout-method name to match `legal_name` when that property is set. No payout until `kyc_state=verified`. Lines still accrue.
- Withholding is a `withholding_rates` table keyed by country and residency. An empty table means zero. No rate is hard-coded.
- Affiliates are `individual` or `business`.
- One balance per affiliate per currency, grouped by product from the commission lines. The balance is derived, not a counter, so concurrent renewals cannot lose an increment.
- A referral code is a billing discount only when the program sets `billing_discount: true`. The default programs leave it off, and `ResolveCode` returns `billing_discount_enabled=false`.

## Idempotency without locks

Partial unique indexes (active attribution, non-reversed commission lines, one open review) live in the SQL migration. That is the Postgres-specific part. Updates that decide a race use `RowsAffected`.

GORM's shared `*gorm.DB` from the frame pool keeps the previous row's primary key on the statement. Conditional updates therefore use a fresh statement or a direct `UPDATE ... WHERE` so a stale id cannot be ANDed into the predicate. Those statements are portable SQL in the repository, not in the business package.

The evidence body is `text`, not `jsonb`. Postgres rewrites jsonb, which would break `sha256(prev || body)`.

A reversed line is excluded from the cycle unique index so the partial-refund remainder can keep the same rule and cycle. The negative line uses rule id `rev:<rule>`. The design's non-partial unique cannot represent that example.

## What this service does not do

It does not call `service-files` `apps/redirect`. Links are `atc_` click ids under `/affiliate/go/`. Link codes use the tail of an xid so they do not collide with redirect slugs or with each other inside one second.

Ledger transaction ids are `afc-`, `afp-`, `afw-` plus a lowercased xid, inside ledger's `[0-9a-z_-]{3,40}`. A repeat is treated as success.

Periodic work is the ten Trustage workflows under `pkg/trustage/workflows`, registered on the setup path. There is no in-process ticker.

## Worked examples

`TestWorkedExample_OneOffMobileMoney` and `TestWorkedExample_RecurringRefundAndChargeback` follow the design's numbers, including the half-even refund of USD 12.25 to −6.12 with a 6.13 remainder.
