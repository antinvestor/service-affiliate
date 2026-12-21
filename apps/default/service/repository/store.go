// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Store is plain GORM. Coordination is unique constraints, idempotency keys
// and conditional updates. There is no SELECT FOR UPDATE and no advisory lock.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pitabwire/frame/v3/datastore/pool"
	"github.com/pitabwire/util"
	"github.com/pitabwire/util/decimalx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
)

// ErrDuplicate is a unique-constraint conflict.
var ErrDuplicate = errors.New("duplicate")

// ErrNotFound is a missing row.
var ErrNotFound = errors.New("not found")

// ErrInvalid is a caller error.
var ErrInvalid = errors.New("invalid")

// Store is the affiliate database.
type Store struct {
	pool pool.Pool
}

// NewStore builds a store on a frame pool.
func NewStore(p pool.Pool) *Store { return &Store{pool: p} }

// fresh starts a new statement. The pool reuses a *gorm.DB, and a later
// Update would otherwise keep the previous row's primary key in its WHERE.
func (s *Store) fresh(ctx context.Context, readOnly bool) *gorm.DB {
	return s.pool.DB(ctx, readOnly).Session(&gorm.Session{NewDB: true})
}

func (s *Store) write(ctx context.Context) *gorm.DB { return s.fresh(ctx, false) }
func (s *Store) read(ctx context.Context) *gorm.DB  { return s.fresh(ctx, true) }

func isDup(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func miss(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// Insert creates a row. The caller sets tenancy fields. ID is generated when empty.
func (s *Store) Insert(ctx context.Context, row any) error {
	if err := s.write(ctx).Create(row).Error; err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("insert: %w", err)
	}
	return nil
}

// NewID is a xid, the same generator frame uses.
func NewID() string { return util.IDString() }

func (s *Store) AffiliateByProfile(ctx context.Context, partition, profile string) (*models.Affiliate, error) {
	var row models.Affiliate
	err := s.read(ctx).Where("partition_id = ? AND profile_id = ?", partition, profile).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Affiliate(ctx context.Context, id string) (*models.Affiliate, error) {
	var row models.Affiliate
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) ProgramByKey(ctx context.Context, partition, key string) (*models.Program, error) {
	var row models.Program
	err := s.read(ctx).Where("partition_id = ? AND key = ?", partition, key).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Programs(ctx context.Context, partition string) ([]models.Program, error) {
	var rows []models.Program
	err := s.read(ctx).Where("partition_id = ?", partition).Find(&rows).Error
	return rows, err
}

func (s *Store) Program(ctx context.Context, id string) (*models.Program, error) {
	var row models.Program
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) PlanVersions(ctx context.Context, programID string) ([]models.PlanVersion, error) {
	var rows []models.PlanVersion
	err := s.read(ctx).Where("program_id = ?", programID).Order("plan_key, plan_version").Find(&rows).Error
	return rows, err
}

func (s *Store) PlanVersion(ctx context.Context, programID, key string, version int) (*models.PlanVersion, error) {
	var row models.PlanVersion
	err := s.read(ctx).Where("program_id = ? AND plan_key = ? AND plan_version = ?", programID, key, version).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) PlanVersionByID(ctx context.Context, id string) (*models.PlanVersion, error) {
	var row models.PlanVersion
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) LinkByCode(ctx context.Context, code string) (*models.Link, error) {
	var row models.Link
	err := s.read(ctx).Where("code = ?", code).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) CodeByValue(ctx context.Context, partition, code string) (*models.Code, error) {
	var row models.Code
	err := s.read(ctx).Where("partition_id = ? AND lower(code) = lower(?)", partition, code).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) TouchByClick(ctx context.Context, clickID string) (*models.Touch, error) {
	var row models.Touch
	err := s.read(ctx).Where("click_id = ?", clickID).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Touch(ctx context.Context, id string) (*models.Touch, error) {
	var row models.Touch
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

// Supersede moves an active attribution aside so a coupon can take its place.
func (s *Store) Supersede(ctx context.Context, id string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE attributions SET state = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND deleted_at IS NULL`,
		models.AttrSuperseded, now, id, models.AttrActive)
	return n == 1, err
}

func (s *Store) ActiveAttribution(ctx context.Context, programID, subject string) (*models.Attribution, error) {
	var row models.Attribution
	err := s.read(ctx).Where("program_id = ? AND subject_profile_id = ? AND state = ?", programID, subject, models.AttrActive).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Attribution(ctx context.Context, id string) (*models.Attribution, error) {
	var row models.Attribution
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) ConversionByKey(ctx context.Context, partition, key string) (*models.Conversion, error) {
	var row models.Conversion
	err := s.read(ctx).Where("partition_id = ? AND idempotency_key = ?", partition, key).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) SetConversionAttribution(ctx context.Context, conversionID, attributionID string) error {
	n, err := s.rows(ctx, "UPDATE conversions SET attribution_id = ? WHERE id = ? AND deleted_at IS NULL", attributionID, conversionID)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("conversion %s: %w", conversionID, ErrNotFound)
	}
	return nil
}

func (s *Store) Conversion(ctx context.Context, id string) (*models.Conversion, error) {
	var row models.Conversion
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) LinesByConversion(ctx context.Context, conversionID string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).Where("conversion_id = ?", conversionID).Find(&rows).Error
	return rows, err
}

func (s *Store) Line(ctx context.Context, id string) (*models.CommissionLine, error) {
	var row models.CommissionLine
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) LinesForAffiliate(ctx context.Context, affiliateID string, limit int) ([]models.CommissionLine, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []models.CommissionLine
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("created_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) MaxCycle(ctx context.Context, attributionID, ruleID string) (int, error) {
	var max int
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("attribution_id = ? AND rule_id = ?", attributionID, ruleID).
		Select("COALESCE(MAX(cycle_no), 0)").Scan(&max).Error
	return max, err
}

func (s *Store) CountRuleLines(ctx context.Context, attributionID, ruleID string) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("attribution_id = ? AND rule_id = ? AND kind = ? AND state <> ?", attributionID, ruleID, models.LineCommission, models.StateRejected).
		Count(&n).Error
	return n, err
}

func (s *Store) SubjectHasType(ctx context.Context, attributionID, convType string, since time.Time) (bool, error) {
	var n int64
	err := s.read(ctx).Model(&models.Conversion{}).
		Where("attribution_id = ? AND conversion_type = ? AND occurred_at >= ?", attributionID, convType, since).
		Count(&n).Error
	return n > 0, err
}

func (s *Store) SumRule(ctx context.Context, attributionID, ruleID, currency string) (decimalx.Decimal, error) {
	var total decimalx.Decimal
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("attribution_id = ? AND (rule_id = ? OR rule_id = ?) AND currency = ? AND state NOT IN ?",
			attributionID, ruleID, "cap:"+ruleID, currency, []string{models.StateRejected, models.StateReversed}).
		Select("COALESCE(SUM(amount), 0)").Scan(&total).Error
	return total, err
}

// ClaimHeld moves one held line to payable. RowsAffected == 1 means this caller won.
func (s *Store) ClaimHeld(ctx context.Context, id string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND hold_until IS NOT NULL AND hold_until <= ?
		  AND open_fraud_flags = 0 AND hold_reason NOT LIKE 'gate:%' AND deleted_at IS NULL`,
		models.StatePayable, now, now, id, models.StateHeld, now)
	return n == 1, err
}

// DueHeld returns a page of lines whose hold has elapsed.
func (s *Store) DueHeld(ctx context.Context, limit int, now time.Time) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).
		Where("state = ? AND hold_until IS NOT NULL AND hold_until <= ? AND open_fraud_flags = 0 AND hold_reason NOT LIKE 'gate:%'",
			models.StateHeld, now).
		Order("hold_until").Limit(limit).Find(&rows).Error
	return rows, err
}

// ExpiredGates returns gated lines whose window has passed.
func (s *Store) ExpiredGates(ctx context.Context, limit int, now time.Time) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).
		Where("state = ? AND hold_reason LIKE 'gate:%' AND gate_deadline IS NOT NULL AND gate_deadline <= ?", models.StateHeld, now).
		Limit(limit).Find(&rows).Error
	return rows, err
}

// RejectHeld rejects a held line only while it is still held.
func (s *Store) RejectHeld(ctx context.Context, id, reason string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, hold_reason = ?, state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND deleted_at IS NULL`,
		models.StateRejected, reason, now, now, id, models.StateHeld)
	return n == 1, err
}

// ClearGate starts the payment hold once every required quality fact exists.
func (s *Store) ClearGate(ctx context.Context, id string, until time.Time, reason string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET hold_until = ?, hold_reason = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND hold_reason LIKE 'gate:%' AND deleted_at IS NULL`,
		until, reason, now, id, models.StateHeld)
	return n == 1, err
}

// MarkReversed moves a line to reversed from held, payable or paid.
func (s *Store) MarkReversed(ctx context.Context, id string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state IN (?, ?, ?, ?) AND deleted_at IS NULL`,
		models.StateReversed, now, now, id,
		models.StateHeld, models.StatePayable, models.StatePaid, models.StateInPayout)
	return n == 1, err
}

// ClaimPayable attaches a line to a payout item.
func (s *Store) ClaimPayable(ctx context.Context, id, payoutItemID string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, payout_item_id = ?, state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND payout_item_id = '' AND deleted_at IS NULL`,
		models.StateInPayout, payoutItemID, now, now, id, models.StatePayable)
	return n == 1, err
}

// ReleaseClaim returns a line to payable after a failed payout.
func (s *Store) ReleaseClaim(ctx context.Context, id string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, payout_item_id = '', state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND deleted_at IS NULL`,
		models.StatePayable, now, now, id, models.StateInPayout)
	return n == 1, err
}

// MarkPaid marks an in-payout line paid.
func (s *Store) MarkPaid(ctx context.Context, id, ledgerID string, now time.Time) (bool, error) {
	n, err := s.rows(ctx, `UPDATE commission_lines
		SET state = ?, ledger_tx_id = ?, state_changed_at = ?, modified_at = ?, version = version + 1
		WHERE id = ? AND state = ? AND deleted_at IS NULL`,
		models.StatePaid, ledgerID, now, now, id, models.StateInPayout)
	return n == 1, err
}

// SetLedger records the deterministic ledger transaction id once.
func (s *Store) SetLedger(ctx context.Context, id, ledgerID string) error {
	_, err := s.rows(ctx, `UPDATE commission_lines SET ledger_tx_id = ?
		WHERE id = ? AND ledger_tx_id = '' AND deleted_at IS NULL`, ledgerID, id)
	return err
}

func (s *Store) PayableForAffiliate(ctx context.Context, affiliateID, currency string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).
		Where("affiliate_id = ? AND currency = ? AND state = ?", affiliateID, currency, models.StatePayable).
		Find(&rows).Error
	return rows, err
}

func (s *Store) LinesInPayout(ctx context.Context, payoutItemID string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).Where("payout_item_id = ?", payoutItemID).Find(&rows).Error
	return rows, err
}

func (s *Store) GatedLines(ctx context.Context, attributionID string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).
		Where("attribution_id = ? AND state = ? AND hold_reason LIKE 'gate:%'", attributionID, models.StateHeld).
		Find(&rows).Error
	return rows, err
}

// EvidenceHead is the last chain row for an affiliate.
func (s *Store) EvidenceHead(ctx context.Context, affiliateID string) (*models.EvidenceEvent, error) {
	var row models.EvidenceEvent
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("seq DESC").First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

// EvidenceAll returns the chain in order.
func (s *Store) EvidenceAll(ctx context.Context, affiliateID string) ([]models.EvidenceEvent, error) {
	var rows []models.EvidenceEvent
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("seq ASC").Find(&rows).Error
	return rows, err
}

// AppendEvidence inserts the next hash. On a sequence conflict the caller retries.
func (s *Store) AppendEvidence(ctx context.Context, row *models.EvidenceEvent) error {
	return s.Insert(ctx, row)
}

func (s *Store) MarkBeacon(ctx context.Context, clickID string, at time.Time) error {
	res := s.write(ctx).Exec(
		"UPDATE touches SET beacon_at = ? WHERE click_id = ? AND deleted_at IS NULL", at, clickID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("beacon for %s: %w", clickID, ErrNotFound)
	}
	return nil
}

func (s *Store) SetFraudHold(ctx context.Context, affiliateID string, hold bool) error {
	return s.write(ctx).Model(&models.Affiliate{}).Where("id = ?", affiliateID).Update("fraud_hold", hold).Error
}

func (s *Store) SetPayoutMethod(ctx context.Context, affiliateID, methodID string) error {
	return s.write(ctx).Model(&models.Affiliate{}).Where("id = ?", affiliateID).
		Update("payout_method_id", methodID).Error
}

func (s *Store) UpdateKYC(ctx context.Context, affiliateID, state, tier string) error {
	return s.write(ctx).Model(&models.Affiliate{}).Where("id = ?", affiliateID).
		Updates(map[string]any{"kyc_state": state, "tier": tier, "modified_at": time.Now().UTC()}).Error
}

func (s *Store) Withholding(ctx context.Context, country, residency string) (string, bool, error) {
	var row models.WithholdingRate
	err := s.read(ctx).Where("country = ? AND residency = ?", country, residency).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return row.Rate, true, nil
}

func (s *Store) CountTouchesSince(ctx context.Context, affiliateID string, since time.Time) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.Touch{}).Where("affiliate_id = ? AND landed_at >= ?", affiliateID, since).Count(&n).Error
	return n, err
}

func (s *Store) CountNetAttributions(ctx context.Context, affiliateID, ipNet string, since time.Time) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.Attribution{}).
		Where("affiliate_id = ? AND ip_net_hash = ? AND ip_net_hash <> '' AND frozen_at >= ? AND state = ?",
			affiliateID, ipNet, since, models.AttrActive).
		Count(&n).Error
	return n, err
}

func (s *Store) MonetaryCount(ctx context.Context, affiliateID string, since time.Time) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.Conversion{}).
		Where("kind = ? AND occurred_at >= ? AND attribution_id IN (?)",
			"MONETARY", since,
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID)).
		Count(&n).Error
	return n, err
}

func (s *Store) ReversalCount(ctx context.Context, affiliateID string, since time.Time) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.Conversion{}).
		Where("kind = ? AND occurred_at >= ? AND attribution_id IN (?)",
			"REVERSAL", since,
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID)).
		Count(&n).Error
	return n, err
}

func (s *Store) ChargebackCount(ctx context.Context, affiliateID string) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.Conversion{}).
		Where("kind = ? AND reversal_reason = ? AND attribution_id IN (?)",
			"REVERSAL", "CHARGEBACK",
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID)).
		Count(&n).Error
	return n, err
}

func (s *Store) OpenReview(ctx context.Context, subjectID string) (*models.ReviewItem, error) {
	var row models.ReviewItem
	err := s.read(ctx).Where("subject_id = ? AND state = ?", subjectID, models.ReviewOpen).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Review(ctx context.Context, id string) (*models.ReviewItem, error) {
	var row models.ReviewItem
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

// DecideReview closes an open review. Only one caller wins.
func (s *Store) DecideReview(ctx context.Context, id, decision, note, by string, now time.Time) (bool, error) {
	res := s.write(ctx).Model(&models.ReviewItem{}).
		Where("id = ? AND state = ?", id, models.ReviewOpen).
		Updates(map[string]any{
			"state": decision, "decision": decision, "note": note, "assignee": by,
			"decided_at": now, "modified_at": now, "version": gorm.Expr("version + 1"),
		})
	return res.RowsAffected == 1, res.Error
}

func (s *Store) ClearFlags(ctx context.Context, lineID string) error {
	return s.write(ctx).Model(&models.CommissionLine{}).Where("id = ?", lineID).
		Updates(map[string]any{"open_fraud_flags": 0, "modified_at": time.Now().UTC()}).Error
}

func (s *Store) HashesOfDay(ctx context.Context, partition, day string) ([]string, error) {
	var hashes []string
	err := s.read(ctx).Model(&models.EvidenceEvent{}).
		Where("partition_id = ? AND to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') = ?", partition, day).
		Order("hash").Pluck("hash", &hashes).Error
	return hashes, err
}

func (s *Store) PayoutItem(ctx context.Context, id string) (*models.PayoutItem, error) {
	var row models.PayoutItem
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) SubmittedItems(ctx context.Context, limit int) ([]models.PayoutItem, error) {
	var rows []models.PayoutItem
	err := s.read(ctx).Where("state = ?", models.PayoutSubmitted).Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) SetPayoutState(ctx context.Context, id, from, to, paymentID, provider string) (bool, error) {
	updates := map[string]any{"state": to, "modified_at": time.Now().UTC(), "version": gorm.Expr("version + 1")}
	if paymentID != "" {
		updates["payment_id"] = paymentID
	}
	if provider != "" {
		updates["provider_ref"] = provider
	}
	res := s.write(ctx).Model(&models.PayoutItem{}).Where("id = ? AND state = ?", id, from).Updates(updates)
	return res.RowsAffected == 1, res.Error
}

func (s *Store) BalanceRows(ctx context.Context, affiliateID string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).Where("affiliate_id = ? AND state IN ?", affiliateID,
		[]string{models.StateHeld, models.StatePayable, models.StateInPayout, models.StatePaid}).Find(&rows).Error
	return rows, err
}

func (s *Store) Links(ctx context.Context, affiliateID string, limit int) ([]models.Link, error) {
	var rows []models.Link
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("created_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) PayoutItems(ctx context.Context, affiliateID string, limit int) ([]models.PayoutItem, error) {
	var rows []models.PayoutItem
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("created_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) Batch(ctx context.Context, id string) (*models.PayoutBatch, error) {
	var row models.PayoutBatch
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Disputes(ctx context.Context, affiliateID string) ([]models.Dispute, error) {
	var rows []models.Dispute
	err := s.read(ctx).Where("affiliate_id = ?", affiliateID).Order("created_at DESC").Find(&rows).Error
	return rows, err
}

func (s *Store) Dispute(ctx context.Context, id string) (*models.Dispute, error) {
	var row models.Dispute
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) PayoutMethod(ctx context.Context, id string) (*models.PayoutMethod, error) {
	var row models.PayoutMethod
	err := s.read(ctx).First(&row, "id = ?", id).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) FraudForSubject(ctx context.Context, subjectID string) ([]models.FraudDecision, error) {
	var rows []models.FraudDecision
	err := s.read(ctx).Where("subject_id = ?", subjectID).Order("created_at").Find(&rows).Error
	return rows, err
}

func (s *Store) LinesReversing(ctx context.Context, lineID string) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).Where("reverses_line_id = ?", lineID).Find(&rows).Error
	return rows, err
}

func (s *Store) ActiveAffiliates(ctx context.Context, limit int) ([]models.Affiliate, error) {
	var rows []models.Affiliate
	err := s.read(ctx).Where("state = ?", models.AffiliateActive).Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) RecentLines(ctx context.Context, limit int) ([]models.CommissionLine, error) {
	var rows []models.CommissionLine
	err := s.read(ctx).Where("state IN ?", []string{models.StateHeld, models.StatePayable}).
		Order("created_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) SetLineFlags(ctx context.Context, id string, score, flags int, now time.Time) error {
	return s.write(ctx).Model(&models.CommissionLine{}).Where("id = ? AND state = ?", id, models.StateHeld).
		Updates(map[string]any{
			"risk_score": score, "open_fraud_flags": flags, "modified_at": now,
			"version": gorm.Expr("version + 1"),
		}).Error
}

func (s *Store) UpsertWatch(ctx context.Context, row *models.SubscriptionWatch) error {
	err := s.write(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "subscription_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"state", "last_event", "cancelled", "plan_id", "profile_id", "modified_at"}),
	}).Create(row).Error
	if isDup(err) {
		return s.write(ctx).Model(&models.SubscriptionWatch{}).Where("subscription_id = ?", row.SubscriptionID).
			Updates(map[string]any{
				"state": row.State, "last_event": row.LastEvent, "cancelled": row.Cancelled,
				"plan_id": row.PlanID, "profile_id": row.ProfileID, "modified_at": time.Now().UTC(),
			}).Error
	}
	return err
}

func (s *Store) Watch(ctx context.Context, subscriptionID string) (*models.SubscriptionWatch, error) {
	var row models.SubscriptionWatch
	err := s.read(ctx).Where("subscription_id = ?", subscriptionID).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) OldTouches(ctx context.Context, before time.Time, limit int) ([]models.Touch, error) {
	var rows []models.Touch
	err := s.read(ctx).Where("landed_at < ? AND profile_id = ''", before).Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) DeleteTouch(ctx context.Context, id string) error {
	return s.write(ctx).Unscoped().Delete(&models.Touch{}, "id = ? AND profile_id = ''", id).Error
}

func (s *Store) PendingErasures(ctx context.Context, limit int) ([]models.ErasureRequest, error) {
	var rows []models.ErasureRequest
	err := s.read(ctx).Where("done = ?", false).Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) TombstoneSubject(ctx context.Context, partition, profile, alias string) error {
	db := s.write(ctx)
	if err := db.Model(&models.Attribution{}).
		Where("partition_id = ? AND subject_profile_id = ?", partition, profile).
		Updates(map[string]any{"subject_profile_id": alias}).Error; err != nil {
		return err
	}
	return db.Model(&models.Conversion{}).
		Where("partition_id = ? AND subject_profile_id = ?", partition, profile).
		Update("subject_profile_id", alias).Error
}

func (s *Store) MarkErasureDone(ctx context.Context, id string) error {
	return s.write(ctx).Model(&models.ErasureRequest{}).Where("id = ?", id).Update("done", true).Error
}

func (s *Store) QualityInputs(ctx context.Context, affiliateID string) (activated, retained, refunded, total int64, err error) {
	base := s.read(ctx).Model(&models.Conversion{}).
		Where("attribution_id IN (?)", s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID))
	if err = base.Where("kind <> ?", "REVERSAL").Count(&total).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	if err = base.Where("conversion_type IN ?", []string{"job.first_posted", "signup", "email.verified"}).Count(&activated).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	if err = s.read(ctx).Model(&models.Conversion{}).
		Where("conversion_type = ? AND attribution_id IN (?)", "retention.d30",
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID)).
		Count(&retained).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	if err = s.read(ctx).Model(&models.Conversion{}).
		Where("kind = ? AND attribution_id IN (?)", "REVERSAL",
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID)).
		Count(&refunded).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	return activated, retained, refunded, total, nil
}

func (s *Store) PaidLineCount(ctx context.Context, affiliateID string) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("affiliate_id = ? AND state = ?", affiliateID, models.StatePaid).Count(&n).Error
	return n, err
}

func (s *Store) SetTier(ctx context.Context, id, tier string, contractDays int) error {
	n, err := s.rows(ctx, "UPDATE affiliates SET tier = ?, contract_hold_days = ?, modified_at = ? WHERE id = ? AND deleted_at IS NULL",
		tier, contractDays, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("set tier %s: %w", id, ErrNotFound)
	}
	return nil
}

// RowsForTest runs a statement from tests that tamper with a chain on purpose.
func (s *Store) RowsForTest(ctx context.Context, query string, args ...any) (int64, error) {
	return s.rows(ctx, query, args...)
}

// rows runs one conditional update. RowsAffected is how callers tell a lost race from a write.
func (s *Store) rows(ctx context.Context, query string, args ...any) (int64, error) {
	res := s.write(ctx).Exec(query, args...)
	return res.RowsAffected, res.Error
}

func (s *Store) SetQuality(ctx context.Context, id, score string) error {
	return s.write(ctx).Model(&models.Affiliate{}).Where("id = ?", id).Update("quality_score", score).Error
}

func (s *Store) ConversionTypes(ctx context.Context, programID string) ([]models.ConversionType, error) {
	var rows []models.ConversionType
	err := s.read(ctx).Where("program_id = ?", programID).Find(&rows).Error
	return rows, err
}

func (s *Store) DuplicateContact(ctx context.Context, programID, emailHash, phoneHash, device string, exceptSubject string) (bool, error) {
	q := s.read(ctx).Model(&models.Attribution{}).Where("program_id = ? AND subject_profile_id <> ? AND state = ?", programID, exceptSubject, models.AttrActive)
	switch {
	case emailHash != "":
		q = q.Where("email_hash = ?", emailHash)
	case phoneHash != "":
		q = q.Where("phone_hash = ?", phoneHash)
	case device != "":
		q = q.Where("device_id = ?", device)
	default:
		return false, nil
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}

func (s *Store) AffiliateInstrument(ctx context.Context, affiliateID, fingerprint string) (bool, error) {
	if fingerprint == "" {
		return false, nil
	}
	var method int64
	err := s.read(ctx).Model(&models.PayoutMethod{}).
		Where("affiliate_id = ? AND account_hash = ?", affiliateID, fingerprint).Count(&method).Error
	if err != nil || method > 0 {
		return method > 0, err
	}
	var n int64
	err = s.read(ctx).Model(&models.Conversion{}).
		Where("attribution_id IN (?) AND attributes::text LIKE ?",
			s.read(ctx).Model(&models.Attribution{}).Select("id").Where("affiliate_id = ?", affiliateID),
			"%"+fingerprint+"%").Count(&n).Error
	return n > 0, err
}

func (s *Store) PeriodPayableCount(ctx context.Context, affiliateID string, from, to time.Time) (int64, error) {
	var n int64
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("affiliate_id = ? AND kind = ? AND state_changed_at >= ? AND state_changed_at < ? AND state IN ?",
			affiliateID, models.LineCommission, from, to,
			[]string{models.StatePayable, models.StateInPayout, models.StatePaid}).
		Count(&n).Error
	return n, err
}

func (s *Store) PeriodPayableSum(ctx context.Context, affiliateID, currency string, from, to time.Time) (decimalx.Decimal, error) {
	var total decimalx.Decimal
	err := s.read(ctx).Model(&models.CommissionLine{}).
		Where("affiliate_id = ? AND currency = ? AND kind = ? AND state_changed_at >= ? AND state_changed_at < ? AND state IN ?",
			affiliateID, currency, models.LineCommission, from, to,
			[]string{models.StatePayable, models.StateInPayout, models.StatePaid}).
		Select("COALESCE(SUM(amount), 0)").Scan(&total).Error
	return total, err
}

func (s *Store) OpenReviews(ctx context.Context, limit int) ([]models.ReviewItem, error) {
	var rows []models.ReviewItem
	err := s.read(ctx).Where("state = ?", models.ReviewOpen).Order("created_at").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) Seal(ctx context.Context, partition, day string) (*models.EvidenceSeal, error) {
	var row models.EvidenceSeal
	err := s.read(ctx).Where("partition_id = ? AND day = ?", partition, day).First(&row).Error
	if err != nil {
		return nil, miss(err)
	}
	return &row, nil
}

func (s *Store) Partitions(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.read(ctx).Model(&models.Program{}).Distinct().Pluck("partition_id", &ids).Error
	return ids, err
}

func (s *Store) ResolveDispute(ctx context.Context, id, resolution, lineID string, now time.Time) (bool, error) {
	res := s.write(ctx).Model(&models.Dispute{}).Where("id = ? AND state = ?", id, models.DisputeOpen).
		Updates(map[string]any{
			"state": models.DisputeResolved, "resolution": resolution, "resolution_line_id": lineID,
			"modified_at": now, "version": gorm.Expr("version + 1"),
		})
	return res.RowsAffected == 1, res.Error
}
