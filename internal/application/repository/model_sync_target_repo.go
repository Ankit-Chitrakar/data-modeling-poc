package repository

import (
	"context"
	"errors"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ModelSyncTargetRepository struct {
	db *pgxpool.Pool
}

func NewModelSyncTargetRepository(db *pgxpool.Pool) ports.ModelSyncTargetRepository {
	return &ModelSyncTargetRepository{db: db}
}

func (r *ModelSyncTargetRepository) UpsertModelSyncTarget(ctx context.Context, t *domain.ModelSyncTarget) error {
	mat := t.MaterializedAs
	if mat == "" {
		mat = "table"
	}
	const q = `
		INSERT INTO model_sync_targets (id, model_id, target_connection_id, target_schema, target_table, identity_key, materialized_as, synced_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (model_id, target_connection_id) DO UPDATE SET
			target_schema = EXCLUDED.target_schema, target_table = EXCLUDED.target_table,
			identity_key = EXCLUDED.identity_key, materialized_as = EXCLUDED.materialized_as, synced_at = EXCLUDED.synced_at`
	_, err := r.db.Exec(ctx, q, t.ID, t.ModelID, t.TargetConnectionID, t.TargetSchema, t.TargetTable, t.IdentityKey, mat, time.Now().UTC())
	if err != nil {
		return apperrors.NewDatabaseError("failed to upsert model sync target", err)
	}
	return nil
}

func (r *ModelSyncTargetRepository) ListAllModelSyncTargets(ctx context.Context) ([]*domain.ModelSyncTarget, error) {
	const q = `
		SELECT id, model_id, target_connection_id, target_schema, target_table, identity_key, materialized_as, synced_at
		FROM model_sync_targets`
	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list sync targets", err)
	}
	defer rows.Close()
	var out []*domain.ModelSyncTarget
	for rows.Next() {
		var t domain.ModelSyncTarget
		if err := rows.Scan(&t.ID, &t.ModelID, &t.TargetConnectionID, &t.TargetSchema, &t.TargetTable, &t.IdentityKey, &t.MaterializedAs, &t.SyncedAt); err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan sync target", err)
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

func (r *ModelSyncTargetRepository) GetModelSyncTarget(ctx context.Context, modelID uuid.UUID) (*domain.ModelSyncTarget, error) {
	const q = `
		SELECT id, model_id, target_connection_id, target_schema, target_table, identity_key, materialized_as, synced_at
		FROM model_sync_targets WHERE model_id = $1 ORDER BY synced_at DESC LIMIT 1`
	var t domain.ModelSyncTarget
	if err := r.db.QueryRow(ctx, q, modelID).Scan(
		&t.ID, &t.ModelID, &t.TargetConnectionID, &t.TargetSchema, &t.TargetTable, &t.IdentityKey, &t.MaterializedAs, &t.SyncedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("sync target not found — run materialize first")
		}
		return nil, apperrors.NewDatabaseError("failed to get sync target", err)
	}
	return &t, nil
}
