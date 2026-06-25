package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FieldAttributeMappingRepository struct {
	db *pgxpool.Pool
}

func NewFieldAttributeMappingRepository(db *pgxpool.Pool) ports.FieldAttributeMappingRepository {
	return &FieldAttributeMappingRepository{db: db}
}

func (r *FieldAttributeMappingRepository) CreateFieldAttributeMapping(ctx context.Context, m *domain.FieldAttributeMapping) (*domain.FieldAttributeMapping, error) {
	const q = `
		INSERT INTO field_attribute_mappings (id, account_id, field_id, attribute_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (field_id, attribute_id) DO UPDATE SET account_id = EXCLUDED.account_id
		RETURNING id, account_id, field_id, attribute_id, created_at`
	var out domain.FieldAttributeMapping
	if err := r.db.QueryRow(ctx, q, m.ID, m.AccountID, m.FieldID, m.AttributeID).
		Scan(&out.ID, &out.AccountID, &out.FieldID, &out.AttributeID, &out.CreatedAt); err != nil {
		return nil, apperrors.NewDatabaseError("failed to create mapping", err)
	}
	return &out, nil
}

func (r *FieldAttributeMappingRepository) DeleteFieldAttributeMapping(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM field_attribute_mappings WHERE id = $1`, id)
	if err != nil {
		return apperrors.NewDatabaseError("failed to delete mapping", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFoundError("mapping not found")
	}
	return nil
}

func (r *FieldAttributeMappingRepository) ListMappingsByFieldID(ctx context.Context, fieldID uuid.UUID) ([]*domain.FieldAttributeMapping, error) {
	const q = `SELECT id, account_id, field_id, attribute_id, created_at FROM field_attribute_mappings WHERE field_id = $1`
	rows, err := r.db.Query(ctx, q, fieldID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to list mappings", err)
	}
	defer rows.Close()
	var out []*domain.FieldAttributeMapping
	for rows.Next() {
		var m domain.FieldAttributeMapping
		if err := rows.Scan(&m.ID, &m.AccountID, &m.FieldID, &m.AttributeID, &m.CreatedAt); err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan mapping", err)
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

// GetCatalogMappingsByModelID joins the full chain for a model across ALL its
// source connections — this is what the materialization engine consumes.
func (r *FieldAttributeMappingRepository) GetCatalogMappingsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.CatalogMappingView, error) {
	const q = `
		SELECT
			fam.id, fam.account_id, fam.field_id,
			mf.name AS field_name, mf.data_type AS field_data_type,
			mf.is_identity_key, mf.rules,
			fam.attribute_id, aa.name AS attribute_name, aa.data_type AS attribute_data_type,
			ca.id AS asset_id, ca.name AS asset_name, ca.schema_name AS asset_schema, ca.path AS asset_path,
			c.id AS connection_id, c.connector_type, fam.created_at
		FROM field_attribute_mappings fam
		JOIN model_fields mf      ON fam.field_id = mf.id
		JOIN asset_attributes aa  ON fam.attribute_id = aa.id
		JOIN connection_assets ca ON aa.connection_asset_id = ca.id
		JOIN connections c        ON ca.connection_id = c.id
		WHERE mf.model_id = $1
		  AND mf.deleted_at IS NULL AND aa.deleted_at IS NULL
		  AND ca.deleted_at IS NULL AND c.deleted_at IS NULL
		ORDER BY c.id, ca.path, mf.name`
	rows, err := r.db.Query(ctx, q, modelID)
	if err != nil {
		return nil, apperrors.NewDatabaseError("failed to get catalog mappings", err)
	}
	defer rows.Close()
	var out []*domain.CatalogMappingView
	for rows.Next() {
		var (
			v     domain.CatalogMappingView
			idKey sql.NullBool
			rules []byte
		)
		if err := rows.Scan(
			&v.ID, &v.AccountID, &v.FieldID, &v.FieldName, &v.FieldDataType,
			&idKey, &rules,
			&v.AttributeID, &v.AttributeName, &v.AttributeDataType,
			&v.AssetID, &v.AssetName, &v.AssetSchema, &v.AssetPath,
			&v.ConnectionID, &v.ConnectorType, &v.CreatedAt,
		); err != nil {
			return nil, apperrors.NewDatabaseError("failed to scan catalog mapping", err)
		}
		if idKey.Valid {
			v.IsIdentityKey = &idKey.Bool
		}
		if len(rules) > 0 {
			_ = json.Unmarshal(rules, &v.Rules)
		}
		out = append(out, &v)
	}
	return out, rows.Err()
}
