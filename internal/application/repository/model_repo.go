package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ModelRepository struct {
	db *pgxpool.Pool
}

func NewModelRepository(db *pgxpool.Pool) ports.ModelRepository {
	return &ModelRepository{db: db}
}

func (r *ModelRepository) CreateModel(ctx context.Context, m *domain.Model) (*domain.Model, error) {
	const q = `
		INSERT INTO models (id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at, deleted_at`
	out, err := scanModel(r.db.QueryRow(ctx, q,
		m.ID, m.AccountID, m.Name, nullUUID(m.ParentModelID), nullString(m.Description), m.IsSystemDefined, m.CreatedAt, m.UpdatedAt))
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to create model", err)
	}
	return out, nil
}

func (r *ModelRepository) GetModelByID(ctx context.Context, id uuid.UUID) (*domain.Model, error) {
	const q = `
		SELECT id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at, deleted_at
		FROM models WHERE id = $1 AND deleted_at IS NULL`
	out, err := scanModel(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("model not found")
		}
		return nil, apperrors.NewDatabaseError("failed to get model", err)
	}
	return out, nil
}

func (r *ModelRepository) ListModels(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Model, error) {
	const q = `
		SELECT id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at, deleted_at
		FROM models WHERE account_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC LIMIT $2 OFFSET $3`
	return r.queryModels(ctx, q, accountID, limit, offset)
}

func (r *ModelRepository) ListChildModels(ctx context.Context, parentModelID uuid.UUID) ([]*domain.Model, error) {
	const q = `
		SELECT id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at, deleted_at
		FROM models WHERE parent_model_id = $1 AND deleted_at IS NULL ORDER BY name`
	return r.queryModels(ctx, q, parentModelID)
}

func (r *ModelRepository) queryModels(ctx context.Context, q string, args ...any) ([]*domain.Model, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list models", err)
	}
	defer rows.Close()
	var out []*domain.Model
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan model", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ModelRepository) UpdateModel(ctx context.Context, m *domain.Model) (*domain.Model, error) {
	const q = `
		UPDATE models SET name = $2, description = $3, updated_at = $4
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, account_id, name, parent_model_id, description, is_system_defined, created_at, updated_at, deleted_at`
	out, err := scanModel(r.db.QueryRow(ctx, q, m.ID, m.Name, nullString(m.Description), m.UpdatedAt))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("model not found")
		}
		return nil, apperrors.NewDatabaseError("failed to update model", err)
	}
	return out, nil
}

// DeleteModel hard-deletes a model with its fields, their mappings, and sync
// targets, in one transaction. Any child models are detached (parent set NULL).
func (r *ModelRepository) DeleteModel(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperrors.NewDatabaseError("failed to begin delete tx", err)
	}
	defer tx.Rollback(ctx)

	stmts := []string{
		`DELETE FROM field_attribute_mappings WHERE field_id IN (SELECT id FROM model_fields WHERE model_id = $1)`,
		`DELETE FROM model_fields WHERE model_id = $1`,
		`DELETE FROM model_sync_targets WHERE model_id = $1`,
		`UPDATE models SET parent_model_id = NULL WHERE parent_model_id = $1`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s, id); err != nil {
			return apperrors.NewDatabaseError("failed to delete model dependents", err)
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM models WHERE id = $1`, id)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete model", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFoundError("model not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return apperrors.NewDatabaseError("failed to commit delete", err)
	}
	return nil
}

func (r *ModelRepository) CreateModelField(ctx context.Context, f *domain.ModelField) (*domain.ModelField, error) {
	rulesJSON, err := json.Marshal(f.Rules)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to encode field rules", err)
	}
	const q = `
		INSERT INTO model_fields (id, account_id, model_id, name, data_type, is_required, is_identity_key, rules, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, account_id, model_id, name, data_type, is_required, is_identity_key, rules, created_at, updated_at, deleted_at`
	out, err := scanModelField(r.db.QueryRow(ctx, q,
		f.ID, f.AccountID, f.ModelID, f.Name, f.DataType, f.IsRequired, nullBool(f.IsIdentityKey), rulesJSON, f.CreatedAt, f.UpdatedAt))
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to create model field", err)
	}
	return out, nil
}

func (r *ModelRepository) GetModelFieldByID(ctx context.Context, id uuid.UUID) (*domain.ModelField, error) {
	const q = `
		SELECT id, account_id, model_id, name, data_type, is_required, is_identity_key, rules, created_at, updated_at, deleted_at
		FROM model_fields WHERE id = $1 AND deleted_at IS NULL`
	out, err := scanModelField(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("model field not found")
		}
		return nil, apperrors.NewDatabaseError("failed to get model field", err)
	}
	return out, nil
}

func (r *ModelRepository) ListModelFieldsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.ModelField, error) {
	const q = `
		SELECT id, account_id, model_id, name, data_type, is_required, is_identity_key, rules, created_at, updated_at, deleted_at
		FROM model_fields WHERE model_id = $1 AND deleted_at IS NULL ORDER BY name`
	rows, err := r.db.Query(ctx, q, modelID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list model fields", err)
	}
	defer rows.Close()
	var out []*domain.ModelField
	for rows.Next() {
		f, err := scanModelField(rows)
		if err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan model field", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *ModelRepository) UpdateModelField(ctx context.Context, f *domain.ModelField) (*domain.ModelField, error) {
	rulesJSON, err := json.Marshal(f.Rules)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to encode field rules", err)
	}
	const q = `
		UPDATE model_fields SET name = $2, data_type = $3, is_required = $4, is_identity_key = $5, rules = $6, updated_at = $7
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, account_id, model_id, name, data_type, is_required, is_identity_key, rules, created_at, updated_at, deleted_at`
	out, err := scanModelField(r.db.QueryRow(ctx, q, f.ID, f.Name, f.DataType, f.IsRequired, nullBool(f.IsIdentityKey), rulesJSON, f.UpdatedAt))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("model field not found")
		}
		return nil, apperrors.NewDatabaseError("failed to update model field", err)
	}
	return out, nil
}

// DeleteModelField hard-deletes a field and its mappings in one transaction.
func (r *ModelRepository) DeleteModelField(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperrors.NewDatabaseError("failed to begin delete tx", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM field_attribute_mappings WHERE field_id = $1`, id); err != nil {
		return apperrors.NewDatabaseError("failed to delete field mappings", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM model_fields WHERE id = $1`, id)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete model field", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFoundError("model field not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return apperrors.NewDatabaseError("failed to commit delete", err)
	}
	return nil
}

func scanModel(s scanner) (*domain.Model, error) {
	var (
		m       domain.Model
		parent  uuid.NullUUID
		desc    sql.NullString
		deleted sql.NullTime
	)
	if err := s.Scan(&m.ID, &m.AccountID, &m.Name, &parent, &desc, &m.IsSystemDefined, &m.CreatedAt, &m.UpdatedAt, &deleted); err != nil {
		return nil, err
	}
	if parent.Valid {
		m.ParentModelID = &parent.UUID
	}
	if desc.Valid {
		m.Description = &desc.String
	}
	if deleted.Valid {
		m.DeletedAt = &deleted.Time
	}
	return &m, nil
}

func scanModelField(s scanner) (*domain.ModelField, error) {
	var (
		f       domain.ModelField
		idKey   sql.NullBool
		rules   []byte
		deleted sql.NullTime
	)
	if err := s.Scan(&f.ID, &f.AccountID, &f.ModelID, &f.Name, &f.DataType, &f.IsRequired, &idKey, &rules, &f.CreatedAt, &f.UpdatedAt, &deleted); err != nil {
		return nil, err
	}
	if idKey.Valid {
		f.IsIdentityKey = &idKey.Bool
	}
	if len(rules) > 0 {
		_ = json.Unmarshal(rules, &f.Rules) // tolerate legacy/empty
	}
	if deleted.Valid {
		f.DeletedAt = &deleted.Time
	}
	return &f, nil
}

func nullUUID(u *uuid.UUID) uuid.NullUUID {
	if u == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *u, Valid: true}
}

func nullBool(b *bool) sql.NullBool {
	if b == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *b, Valid: true}
}
