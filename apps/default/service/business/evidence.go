// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

func (e *Engine) appendEvidence(ctx context.Context, tenant, partition, affiliateID, kind, ref string, body map[string]string) error {
	if affiliateID == "" {
		return nil
	}
	body["kind"] = kind
	canon := canonical(body)
	for attempt := 0; attempt < 8; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		prev := strings.Repeat("0", 64)
		seq := int64(1)
		head, err := e.Store.EvidenceHead(ctx, affiliateID)
		if err == nil {
			prev = head.Hash
			seq = head.Seq + 1
		} else if !errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("evidence head: %w", err)
		}
		row := &models.EvidenceEvent{
			AffiliateID: affiliateID,
			Seq:         seq,
			PrevHash:    prev,
			Hash:        chainHash(prev, canon),
			Kind:        kind,
			RefID:       ref,
			Body:        canon,
			OccurredAt:  e.now(),
		}
		row.ID = repository.NewID()
		row.TenantID = tenant
		row.PartitionID = partition
		err = e.Store.AppendEvidence(ctx, row)
		if errors.Is(err, repository.ErrDuplicate) {
			continue
		}
		if err != nil {
			return fmt.Errorf("evidence append: %w", err)
		}
		return nil
	}
	return fmt.Errorf("evidence append: sequence conflict")
}

// VerifyChain recomputes one affiliate's chain.
func (e *Engine) VerifyChain(ctx context.Context, affiliateID string) (ok bool, n int, head, mismatch string, err error) {
	rows, err := e.Store.EvidenceAll(ctx, affiliateID)
	if err != nil {
		return false, 0, "", "", err
	}
	prev := strings.Repeat("0", 64)
	for _, row := range rows {
		want := chainHash(prev, row.Body)
		if row.PrevHash != prev || row.Hash != want {
			return false, len(rows), "", fmt.Sprintf("%d", row.Seq), nil
		}
		prev = row.Hash
	}
	if len(rows) == 0 {
		return true, 0, "", "", nil
	}
	return true, len(rows), prev, "", nil
}

// SealDay writes a Merkle root of the day's hashes. A second call is a no-op.
func (e *Engine) SealDay(ctx context.Context, partition, day string) error {
	if _, err := e.Store.Seal(ctx, partition, day); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	hashes, err := e.Store.HashesOfDay(ctx, partition, day)
	if err != nil {
		return err
	}
	row := &models.EvidenceSeal{Day: day, MerkleRoot: merkle(hashes), Count: len(hashes)}
	row.ID = repository.NewID()
	row.PartitionID = partition
	err = e.Store.Insert(ctx, row)
	if errors.Is(err, repository.ErrDuplicate) {
		return nil
	}
	return err
}

func merkle(leaves []string) string {
	if len(leaves) == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:])
	}
	level := make([]string, len(leaves))
	copy(level, leaves)
	for len(level) > 1 {
		if len(level)%2 == 1 {
			level = append(level, level[len(level)-1])
		}
		next := make([]string, 0, len(level)/2)
		for i := 0; i < len(level); i += 2 {
			sum := sha256.Sum256([]byte(level[i] + level[i+1]))
			next = append(next, hex.EncodeToString(sum[:]))
		}
		level = next
	}
	return level[0]
}
