package repository

import (
	"context"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"errors"
)

type AssetRelationshipRepository struct {
	db *pgxpool.Pool
}

func NewAssetRelationshipRepository(db *pgxpool.Pool) ports.AssetRelationshipRepository {
	return &AssetRelationshipRepository{db: db}
}

func (r *AssetRelationshipRepository) CreateAssetRelationship(ctx context.Context, rel *domain.AssetRelationship) (*domain.AssetRelationship, error) {
	const q = `
		INSERT INTO asset_relationships (id, account_id, connection_id, from_asset_id, from_column, to_asset_id, to_column)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, account_id, connection_id, from_asset_id, from_column, to_asset_id, to_column, created_at`
	var out domain.AssetRelationship
	err := r.db.QueryRow(ctx, q, rel.ID, rel.AccountID, rel.ConnectionID, rel.FromAssetID, rel.FromColumn, rel.ToAssetID, rel.ToColumn).
		Scan(&out.ID, &out.AccountID, &out.ConnectionID, &out.FromAssetID, &out.FromColumn, &out.ToAssetID, &out.ToColumn, &out.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, apperrors.NewConflictError("this relationship already exists")
		}
		return nil, apperrors.NewDatabaseError("failed to create relationship", err)
	}
	return &out, nil
}

func (r *AssetRelationshipRepository) ListAssetRelationshipsByConnection(ctx context.Context, connectionID uuid.UUID) ([]*domain.AssetRelationship, error) {
	const q = `
		SELECT r.id, r.account_id, r.connection_id, r.from_asset_id, r.from_column, r.to_asset_id, r.to_column, r.created_at,
		       fa.schema_name, fa.name, ta.schema_name, ta.name
		FROM asset_relationships r
		JOIN connection_assets fa ON r.from_asset_id = fa.id
		JOIN connection_assets ta ON r.to_asset_id   = ta.id
		WHERE r.connection_id = $1
		ORDER BY r.created_at`
	rows, err := r.db.Query(ctx, q, connectionID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list relationships", err)
	}
	defer rows.Close()
	var out []*domain.AssetRelationship
	for rows.Next() {
		var rel domain.AssetRelationship
		if err := rows.Scan(&rel.ID, &rel.AccountID, &rel.ConnectionID, &rel.FromAssetID, &rel.FromColumn,
			&rel.ToAssetID, &rel.ToColumn, &rel.CreatedAt,
			&rel.FromSchema, &rel.FromTable, &rel.ToSchema, &rel.ToTable); err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan relationship", err)
		}
		out = append(out, &rel)
	}
	return out, rows.Err()
}

func (r *AssetRelationshipRepository) DeleteAssetRelationship(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM asset_relationships WHERE id = $1`, id)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete relationship", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFoundError("relationship not found")
	}
	return nil
}
