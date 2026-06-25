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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ConnectionRepository struct {
	db *pgxpool.Pool
}

func NewConnectionRepository(db *pgxpool.Pool) ports.ConnectionRepository {
	return &ConnectionRepository{db: db}
}

func (r *ConnectionRepository) CreateConnection(ctx context.Context, c *domain.Connection) (*domain.Connection, error) {
	const q = `
		INSERT INTO connections (id, account_id, name, description, connector_type, config, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, account_id, name, description, connector_type, config, created_at, updated_at, deleted_at`
	row := r.db.QueryRow(ctx, q,
		c.ID, c.AccountID, c.Name, nullString(c.Description), c.ConnectorType, []byte(c.Config), c.CreatedAt, c.UpdatedAt)
	out, err := scanConnection(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, apperrors.NewConflictError("a connection named " + c.Name + " already exists")
		}
		return nil, apperrors.NewDatabaseError("failed to create connection", err)
	}
	return out, nil
}

func (r *ConnectionRepository) GetConnectionByID(ctx context.Context, id uuid.UUID) (*domain.Connection, error) {
	const q = `
		SELECT id, account_id, name, description, connector_type, config, created_at, updated_at, deleted_at
		FROM connections WHERE id = $1 AND deleted_at IS NULL`
	out, err := scanConnection(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NewNotFoundError("connection not found")
		}
		return nil, apperrors.NewDatabaseError("failed to get connection", err)
	}
	return out, nil
}

func (r *ConnectionRepository) ListConnections(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Connection, error) {
	const q = `
		SELECT id, account_id, name, description, connector_type, config, created_at, updated_at, deleted_at
		FROM connections WHERE account_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.db.Query(ctx, q, accountID, limit, offset)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list connections", err)
	}
	defer rows.Close()
	var out []*domain.Connection
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan connection", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteConnection hard-deletes a connection and everything that hangs off it
// (discovered assets + attributes, any field mappings to those attributes, and
// sync-target rows), in one transaction. The physical data in a target database
// is NOT touched — only this control-plane metadata.
func (r *ConnectionRepository) DeleteConnection(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperrors.NewDatabaseError("failed to begin delete tx", err)
	}
	defer tx.Rollback(ctx)

	stmts := []string{
		`DELETE FROM field_attribute_mappings WHERE attribute_id IN (
			SELECT aa.id FROM asset_attributes aa
			JOIN connection_assets ca ON aa.connection_asset_id = ca.id
			WHERE ca.connection_id = $1)`,
		`DELETE FROM asset_attributes WHERE connection_asset_id IN (
			SELECT id FROM connection_assets WHERE connection_id = $1)`,
		`DELETE FROM connection_assets WHERE connection_id = $1`,
		`DELETE FROM model_sync_targets WHERE target_connection_id = $1`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s, id); err != nil {
			return apperrors.NewDatabaseError("failed to delete connection dependents", err)
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM connections WHERE id = $1`, id)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete connection", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFoundError("connection not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return apperrors.NewDatabaseError("failed to commit delete", err)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConnection(s scanner) (*domain.Connection, error) {
	var (
		c       domain.Connection
		desc    sql.NullString
		cfg     []byte
		deleted sql.NullTime
	)
	if err := s.Scan(&c.ID, &c.AccountID, &c.Name, &desc, &c.ConnectorType, &cfg, &c.CreatedAt, &c.UpdatedAt, &deleted); err != nil {
		return nil, err
	}
	if desc.Valid {
		c.Description = &desc.String
	}
	c.Config = cfg
	if deleted.Valid {
		c.DeletedAt = &deleted.Time
	}
	return &c, nil
}

func nullString(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}
