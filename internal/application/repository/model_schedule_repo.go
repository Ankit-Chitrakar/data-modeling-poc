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

type ModelScheduleRepository struct {
	db *pgxpool.Pool
}

func NewModelScheduleRepository(db *pgxpool.Pool) ports.ModelScheduleRepository {
	return &ModelScheduleRepository{db: db}
}

func (r *ModelScheduleRepository) UpsertSchedule(ctx context.Context, s *domain.ModelSchedule) error {
	const q = `
		INSERT INTO model_schedules (id, model_id, interval_seconds, enabled, last_run_at, next_run_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now(), now())
		ON CONFLICT (model_id) DO UPDATE SET
			interval_seconds = EXCLUDED.interval_seconds,
			enabled          = EXCLUDED.enabled,
			next_run_at      = EXCLUDED.next_run_at,
			updated_at       = now()`
	_, err := r.db.Exec(ctx, q, s.ID, s.ModelID, s.IntervalSeconds, s.Enabled, s.LastRunAt, s.NextRunAt)
	if err != nil {
		return apperrors.NewDatabaseError("failed to upsert schedule", err)
	}
	return nil
}

func (r *ModelScheduleRepository) GetSchedule(ctx context.Context, modelID uuid.UUID) (*domain.ModelSchedule, error) {
	const q = `
		SELECT id, model_id, interval_seconds, enabled, last_run_at, next_run_at,
		       created_at, updated_at,
		       last_run_rows_upserted, last_run_rows_rejected,
		       prev_run_rows_upserted, last_run_error
		FROM model_schedules WHERE model_id = $1`
	var s domain.ModelSchedule
	err := r.db.QueryRow(ctx, q, modelID).Scan(
		&s.ID, &s.ModelID, &s.IntervalSeconds, &s.Enabled,
		&s.LastRunAt, &s.NextRunAt, &s.CreatedAt, &s.UpdatedAt,
		&s.LastRunRowsUpserted, &s.LastRunRowsRejected,
		&s.PrevRunRowsUpserted, &s.LastRunError,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("no schedule set for this model")
		}
		return nil, apperrors.NewDatabaseError("failed to get schedule", err)
	}
	return &s, nil
}

func (r *ModelScheduleRepository) DeleteSchedule(ctx context.Context, modelID uuid.UUID) error {
	const q = `DELETE FROM model_schedules WHERE model_id = $1`
	_, err := r.db.Exec(ctx, q, modelID)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete schedule", err)
	}
	return nil
}

func (r *ModelScheduleRepository) ListDueSchedules(ctx context.Context, now time.Time) ([]*domain.ModelSchedule, error) {
	const q = `
		SELECT id, model_id, interval_seconds, enabled, last_run_at, next_run_at,
		       created_at, updated_at,
		       last_run_rows_upserted, last_run_rows_rejected,
		       prev_run_rows_upserted, last_run_error
		FROM model_schedules WHERE enabled = TRUE AND next_run_at <= $1`
	rows, err := r.db.Query(ctx, q, now)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list due schedules", err)
	}
	defer rows.Close()
	var out []*domain.ModelSchedule
	for rows.Next() {
		var s domain.ModelSchedule
		if err := rows.Scan(
			&s.ID, &s.ModelID, &s.IntervalSeconds, &s.Enabled,
			&s.LastRunAt, &s.NextRunAt, &s.CreatedAt, &s.UpdatedAt,
			&s.LastRunRowsUpserted, &s.LastRunRowsRejected,
			&s.PrevRunRowsUpserted, &s.LastRunError,
		); err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan schedule", err)
		}
		out = append(out, &s)
	}
	return out, rows.Err()
}

// UpdateRunStats advances the schedule clock and stores last-run statistics.
// Atomically shifts last_run_rows_upserted → prev_run_rows_upserted before
// writing the new values, so the frontend can always show the row delta.
func (r *ModelScheduleRepository) UpdateRunStats(
	ctx context.Context,
	modelID uuid.UUID,
	lastRunAt, nextRunAt time.Time,
	upserted, rejected int,
	runErr *string,
) error {
	const q = `
		UPDATE model_schedules SET
			prev_run_rows_upserted = last_run_rows_upserted,
			last_run_at            = $2,
			next_run_at            = $3,
			last_run_rows_upserted = $4,
			last_run_rows_rejected = $5,
			last_run_error         = $6,
			updated_at             = now()
		WHERE model_id = $1`
	_, err := r.db.Exec(ctx, q, modelID, lastRunAt, nextRunAt, upserted, rejected, runErr)
	if err != nil {
		return apperrors.NewDatabaseError("failed to update run stats", err)
	}
	return nil
}
