package dto

import (
	"encoding/json"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/google/uuid"
)

// ── Connection ───────────────────────────────────────────────────────────

type CreateConnectionRequest struct {
	Name          string          `json:"name"           binding:"required"`
	Description   *string         `json:"description,omitempty"`
	ConnectorType string          `json:"connector_type" binding:"required"`
	Config        json.RawMessage `json:"config"         binding:"required"`
}

type ConnectionResponse struct {
	ID            string          `json:"id"`
	AccountID     string          `json:"account_id"`
	Name          string          `json:"name"`
	Description   *string         `json:"description,omitempty"`
	ConnectorType string          `json:"connector_type"`
	Config        json.RawMessage `json:"config"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
}

type TestConnectionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// ── Assets ───────────────────────────────────────────────────────────────

type SyncAssetsResponse struct {
	ConnectionID    string                    `json:"connection_id"`
	TablesSynced    int                       `json:"tables_synced"`
	AttributesSynced int                      `json:"attributes_synced"`
	Assets          []*ConnectionAssetResponse `json:"assets"`
}

type ConnectionAssetResponse struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connection_id"`
	Name         string `json:"name"`
	AssetType    string `json:"asset_type"`
	SchemaName   string `json:"schema_name"`
	Path         string `json:"path"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type AssetAttributeResponse struct {
	ID                string `json:"id"`
	ConnectionAssetID string `json:"connection_asset_id"`
	Name              string `json:"name"`
	DataType          string `json:"data_type"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// ── Model ────────────────────────────────────────────────────────────────

type CreateModelRequest struct {
	Name          string     `json:"name"           binding:"required"`
	ParentModelID *uuid.UUID `json:"parent_model_id,omitempty"`
	Description   *string    `json:"description,omitempty"`
}

type UpdateModelRequest struct {
	Name        string  `json:"name" binding:"required"`
	Description *string `json:"description,omitempty"`
}

type ModelResponse struct {
	ID              string  `json:"id"`
	AccountID       string  `json:"account_id"`
	Name            string  `json:"name"`
	ParentModelID   *string `json:"parent_model_id,omitempty"`
	Description     *string `json:"description,omitempty"`
	IsSystemDefined bool    `json:"is_system_defined"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type CreateModelFieldRequest struct {
	ModelID       uuid.UUID         `json:"-"` // injected from URL
	Name          string            `json:"name"      binding:"required"`
	DataType      string            `json:"data_type" binding:"required"`
	IsRequired    bool              `json:"is_required"`
	IsIdentityKey *bool             `json:"is_identity_key,omitempty"`
	Rules         *domain.FieldRules `json:"rules,omitempty"`
}

type UpdateModelFieldRequest struct {
	Name          string            `json:"name"      binding:"required"`
	DataType      string            `json:"data_type" binding:"required"`
	IsRequired    bool              `json:"is_required"`
	IsIdentityKey *bool             `json:"is_identity_key,omitempty"`
	Rules         *domain.FieldRules `json:"rules,omitempty"`
}

type ModelFieldResponse struct {
	ID            string            `json:"id"`
	ModelID       string            `json:"model_id"`
	Name          string            `json:"name"`
	DataType      string            `json:"data_type"`
	IsRequired    bool              `json:"is_required"`
	IsIdentityKey *bool             `json:"is_identity_key,omitempty"`
	Rules         domain.FieldRules `json:"rules"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
}

// ── Mapping ──────────────────────────────────────────────────────────────

type CreateFieldAttributeMappingRequest struct {
	FieldID     uuid.UUID `json:"field_id"     binding:"required"`
	AttributeID uuid.UUID `json:"attribute_id" binding:"required"`
}

type FieldAttributeMappingResponse struct {
	ID          string `json:"id"`
	FieldID     string `json:"field_id"`
	AttributeID string `json:"attribute_id"`
	CreatedAt   string `json:"created_at"`
}

// ── Asset relationships (joins) ────────────────────────────────────────────

type CreateAssetRelationshipRequest struct {
	ConnectionID uuid.UUID `json:"connection_id" binding:"required"`
	FromAssetID  uuid.UUID `json:"from_asset_id" binding:"required"`
	FromColumn   string    `json:"from_column"   binding:"required"`
	ToAssetID    uuid.UUID `json:"to_asset_id"   binding:"required"`
	ToColumn     string    `json:"to_column"     binding:"required"`
}

type AssetRelationshipResponse struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connection_id"`
	FromAssetID  string `json:"from_asset_id"`
	FromTable    string `json:"from_table"`
	FromColumn   string `json:"from_column"`
	ToAssetID    string `json:"to_asset_id"`
	ToTable      string `json:"to_table"`
	ToColumn     string `json:"to_column"`
	CreatedAt    string `json:"created_at"`
}

type CatalogMappingViewResponse struct {
	ID                string            `json:"id"`
	FieldID           string            `json:"field_id"`
	FieldName         string            `json:"field_name"`
	FieldDataType     string            `json:"field_data_type"`
	IsIdentityKey     *bool             `json:"is_identity_key,omitempty"`
	Rules             domain.FieldRules `json:"rules"`
	AttributeID       string            `json:"attribute_id"`
	AttributeName     string `json:"attribute_name"`
	AttributeDataType string `json:"attribute_data_type"`
	AssetID           string `json:"asset_id"`
	AssetName         string `json:"asset_name"`
	AssetSchema       string `json:"asset_schema"`
	AssetPath         string `json:"asset_path"`
	ConnectionID      string `json:"connection_id"`
	ConnectorType     string `json:"connector_type"`
	CreatedAt         string `json:"created_at"`
}

// ── Materialize (Stage 5) ──────────────────────────────────────────────────

type MaterializeRequest struct {
	TargetConnectionID uuid.UUID `json:"target_connection_id" binding:"required"`
	TargetSchema       string    `json:"target_schema"        binding:"required"`
	TargetTable        string    `json:"target_table"         binding:"required"`
	IdentityKey        string    `json:"identity_key"         binding:"required"`
	// MaterializedAs is "table" (default) or "view".
	MaterializedAs string `json:"materialized_as,omitempty"`
}

type MaterializeResponse struct {
	TargetSchema   string `json:"target_schema"`
	TargetTable    string `json:"target_table"`
	MaterializedAs string `json:"materialized_as"`
	TablesMerged   int    `json:"tables_merged"`
	TablesSkipped  int    `json:"tables_skipped"`
	RowsUpserted   int    `json:"rows_upserted"`
	RowsRejected   int    `json:"rows_rejected"` // rows dropped for failing field-rule validation
}

// ── Browse materialized output ─────────────────────────────────────────────

type MaterializedDataRequest struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	// Optional filter — generic over any model field/column.
	FilterColumn string `json:"filter_column,omitempty"`
	FilterValue  string `json:"filter_value,omitempty"`
	FilterOp     string `json:"filter_op,omitempty"` // "eq" (default) | "like"
}

type MaterializedDataResponse struct {
	ModelID        string                   `json:"model_id"`
	TargetSchema   string                   `json:"target_schema"`
	TargetTable    string                   `json:"target_table"`
	MaterializedAs string                   `json:"materialized_as"`
	Count          int                      `json:"count"`
	Limit          int                      `json:"limit"`
	Offset         int                      `json:"offset"`
	Data           []map[string]interface{} `json:"data"`
}

// MaterializedRecordResponse is a single output row looked up by identity value.
// Fully generic: the table, identity column and value type all come from the
// saved sync target, so it works for any model and any identifier.
type MaterializedRecordResponse struct {
	ModelID        string                 `json:"model_id"`
	TargetSchema   string                 `json:"target_schema"`
	TargetTable    string                 `json:"target_table"`
	MaterializedAs string                 `json:"materialized_as"`
	IdentityKey    string                 `json:"identity_key"`
	IdentityValue  string                 `json:"identity_value"`
	Found          bool                   `json:"found"`
	Data           map[string]interface{} `json:"data"`
}

// MaterializedOutput identifies one object written by materialization. Used to
// exclude a model's own output tables/views from the list of mappable sources.
type MaterializedOutput struct {
	ConnectionID string `json:"connection_id"`
	Schema       string `json:"schema"`
	Table        string `json:"table"`
}

// ── Auto-refresh schedule ──────────────────────────────────────────────────

// UpsertScheduleRequest sets (or replaces) the auto-refresh interval for a model.
// Valid values: 1800 (30 min), 3600 (1 hr), 86400 (1 day), 604800 (1 week).
type UpsertScheduleRequest struct {
	IntervalSeconds int `json:"interval_seconds" binding:"required,min=1"`
}

type ScheduleResponse struct {
	ModelID             string  `json:"model_id"`
	IntervalSeconds     int     `json:"interval_seconds"`
	Enabled             bool    `json:"enabled"`
	LastRunAt           *string `json:"last_run_at,omitempty"`
	NextRunAt           string  `json:"next_run_at"`
	CreatedAt           string  `json:"created_at"`
	LastRunRowsUpserted *int    `json:"last_run_rows_upserted,omitempty"`
	LastRunRowsRejected *int    `json:"last_run_rows_rejected,omitempty"`
	PrevRunRowsUpserted *int    `json:"prev_run_rows_upserted,omitempty"`
	LastRunError        *string `json:"last_run_error,omitempty"`
}

// ── Preview / Generate (dry-run, no gold write) ────────────────────────────

// PreviewRequest drives an in-memory merge of all mapped sources for a model.
// IdentityKey is optional — if empty the single field flagged is_identity_key
// is used. Limit caps the rows returned (validation still runs over all rows).
type PreviewRequest struct {
	IdentityKey string `json:"identity_key,omitempty"`
	Limit       int    `json:"limit,omitempty"`
}

// PreviewViolation is one failed validation rule on one row.
type PreviewViolation struct {
	RowIndex int         `json:"row_index"`
	Identity interface{} `json:"identity"`
	Field    string      `json:"field"`
	Rule     string      `json:"rule"`
	Value    interface{} `json:"value"`
	Message  string      `json:"message"`
}

// PreviewResponse is the "this is how my model looks with real data" payload.
type PreviewResponse struct {
	ModelID        string                   `json:"model_id"`
	IdentityKey    string                   `json:"identity_key"`
	Columns        []string                 `json:"columns"`
	SourcesMerged  int                      `json:"sources_merged"`
	SourcesSkipped int                      `json:"sources_skipped"`
	RowCount       int                      `json:"row_count"`
	ValidRows      int                      `json:"valid_rows"`
	ViolationCount int                      `json:"violation_count"`
	Violations     []PreviewViolation       `json:"violations"`
	Rows           []map[string]interface{} `json:"rows"`
}
