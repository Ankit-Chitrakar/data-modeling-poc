package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ConnectionAssetRepository struct {
	db *pgxpool.Pool
}

func NewConnectionAssetRepository(db *pgxpool.Pool) ports.ConnectionAssetRepository {
	return &ConnectionAssetRepository{db: db}
}

func (r *ConnectionAssetRepository) UpsertConnectionAsset(ctx context.Context, a *domain.ConnectionAsset) (*domain.ConnectionAsset, error) {
	const q = `
		INSERT INTO connection_assets (id, account_id, connection_id, name, asset_type, schema_name, path, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (connection_id, path) DO UPDATE SET
			name = EXCLUDED.name, schema_name = EXCLUDED.schema_name,
			updated_at = EXCLUDED.updated_at, deleted_at = NULL
		RETURNING id, account_id, connection_id, name, asset_type, schema_name, path, created_at, updated_at, deleted_at`
	out, err := scanAsset(r.db.QueryRow(ctx, q,
		a.ID, a.AccountID, a.ConnectionID, a.Name, a.AssetType, a.SchemaName, a.Path, a.CreatedAt, a.UpdatedAt))
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to upsert connection asset", err)
	}
	return out, nil
}

// PruneStaleAssets soft-deletes assets of a connection whose path is no longer
// present in the source (keepPaths = paths just discovered), plus their
// attributes. Returns how many assets were pruned. An empty keepPaths prunes all.
func (r *ConnectionAssetRepository) PruneStaleAssets(ctx context.Context, connectionID uuid.UUID, keepPaths []string) (int, error) {
	const qAttrs = `
		UPDATE asset_attributes SET deleted_at = now()
		WHERE deleted_at IS NULL AND connection_asset_id IN (
			SELECT id FROM connection_assets
			WHERE connection_id = $1 AND deleted_at IS NULL AND NOT (path = ANY($2)))`
	if _, err := r.db.Exec(ctx, qAttrs, connectionID, keepPaths); err != nil {
		return 0, apperrors.NewDatabaseError("failed to prune stale attributes", err)
	}
	const qAssets = `
		UPDATE connection_assets SET deleted_at = now()
		WHERE connection_id = $1 AND deleted_at IS NULL AND NOT (path = ANY($2))`
	ct, err := r.db.Exec(ctx, qAssets, connectionID, keepPaths)
	if err != nil {
		return 0, apperrors.NewDatabaseError("failed to prune stale assets", err)
	}
	return int(ct.RowsAffected()), nil
}

// PruneStaleAttributes soft-deletes columns of a surviving asset that no longer
// exist in the source (keepNames = columns just discovered).
func (r *ConnectionAssetRepository) PruneStaleAttributes(ctx context.Context, connectionAssetID uuid.UUID, keepNames []string) error {
	const q = `
		UPDATE asset_attributes SET deleted_at = now()
		WHERE connection_asset_id = $1 AND deleted_at IS NULL AND NOT (name = ANY($2))`
	if _, err := r.db.Exec(ctx, q, connectionAssetID, keepNames); err != nil {
		return apperrors.NewDatabaseError("failed to prune stale attributes", err)
	}
	return nil
}

func (r *ConnectionAssetRepository) GetConnectionAssetByID(ctx context.Context, id uuid.UUID) (*domain.ConnectionAsset, error) {
	const q = `
		SELECT id, account_id, connection_id, name, asset_type, schema_name, path, created_at, updated_at, deleted_at
		FROM connection_assets WHERE id = $1 AND deleted_at IS NULL`
	out, err := scanAsset(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("connection asset not found")
		}
		return nil, apperrors.NewDatabaseError("failed to get connection asset", err)
	}
	return out, nil
}

func (r *ConnectionAssetRepository) ListConnectionAssets(ctx context.Context, connectionID uuid.UUID) ([]*domain.ConnectionAsset, error) {
	const q = `
		SELECT id, account_id, connection_id, name, asset_type, schema_name, path, created_at, updated_at, deleted_at
		FROM connection_assets WHERE connection_id = $1 AND deleted_at IS NULL
		ORDER BY schema_name, name`
	rows, err := r.db.Query(ctx, q, connectionID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list assets", err)
	}
	defer rows.Close()
	var out []*domain.ConnectionAsset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan asset", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *ConnectionAssetRepository) UpsertAssetAttribute(ctx context.Context, attr *domain.AssetAttribute) (*domain.AssetAttribute, error) {
	const q = `
		INSERT INTO asset_attributes (id, account_id, connection_asset_id, name, data_type, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (connection_asset_id, name) DO UPDATE SET
			data_type = EXCLUDED.data_type, updated_at = EXCLUDED.updated_at, deleted_at = NULL
		RETURNING id, account_id, connection_asset_id, name, data_type, created_at, updated_at, deleted_at`
	out, err := scanAttribute(r.db.QueryRow(ctx, q,
		attr.ID, attr.AccountID, attr.ConnectionAssetID, attr.Name, attr.DataType, attr.CreatedAt, attr.UpdatedAt))
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to upsert asset attribute", err)
	}
	return out, nil
}

func (r *ConnectionAssetRepository) ListAssetAttributes(ctx context.Context, connectionAssetID uuid.UUID) ([]*domain.AssetAttribute, error) {
	const q = `
		SELECT id, account_id, connection_asset_id, name, data_type, created_at, updated_at, deleted_at
		FROM asset_attributes WHERE connection_asset_id = $1 AND deleted_at IS NULL ORDER BY name`
	rows, err := r.db.Query(ctx, q, connectionAssetID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list attributes", err)
	}
	defer rows.Close()
	var out []*domain.AssetAttribute
	for rows.Next() {
		a, err := scanAttribute(rows)
		if err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan attribute", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *ConnectionAssetRepository) GetAssetAttributeByID(ctx context.Context, id uuid.UUID) (*domain.AssetAttribute, error) {
	const q = `
		SELECT id, account_id, connection_asset_id, name, data_type, created_at, updated_at, deleted_at
		FROM asset_attributes WHERE id = $1 AND deleted_at IS NULL`
	out, err := scanAttribute(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("attribute not found")
		}
		return nil, apperrors.NewDatabaseError("failed to get attribute", err)
	}
	return out, nil
}

func scanAsset(s scanner) (*domain.ConnectionAsset, error) {
	var (
		a       domain.ConnectionAsset
		deleted sql.NullTime
	)
	if err := s.Scan(&a.ID, &a.AccountID, &a.ConnectionID, &a.Name, &a.AssetType, &a.SchemaName, &a.Path, &a.CreatedAt, &a.UpdatedAt, &deleted); err != nil {
		return nil, err
	}
	if deleted.Valid {
		a.DeletedAt = &deleted.Time
	}
	return &a, nil
}

func scanAttribute(s scanner) (*domain.AssetAttribute, error) {
	var (
		a       domain.AssetAttribute
		deleted sql.NullTime
	)
	if err := s.Scan(&a.ID, &a.AccountID, &a.ConnectionAssetID, &a.Name, &a.DataType, &a.CreatedAt, &a.UpdatedAt, &deleted); err != nil {
		return nil, err
	}
	if deleted.Valid {
		a.DeletedAt = &deleted.Time
	}
	return &a, nil
}
