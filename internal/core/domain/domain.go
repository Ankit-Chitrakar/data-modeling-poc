package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// DefaultAccountID is the single seeded tenant for this POC.
// Matches the row inserted by migration 000001.
var DefaultAccountID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

// Connection is a configured link to one external data source or gold target.
// ConnectorType is the registry key ("postgres", "csv"). Config holds the
// connector-specific credentials/settings as raw JSON (POC: plaintext).
type Connection struct {
	ID            uuid.UUID
	AccountID     uuid.UUID
	Name          string
	Description   *string
	ConnectorType string
	Config        json.RawMessage
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
}

// ConnectionAsset is a discovered table (or CSV file).
//   AssetType | SchemaName        | Path
//   table     | source schema/dir | schema.table | dir/file.csv
type ConnectionAsset struct {
	ID           uuid.UUID
	AccountID    uuid.UUID
	ConnectionID uuid.UUID
	Name         string
	AssetType    string // "table"
	SchemaName   string // source schema (postgres) or directory (csv)
	Path         string // full reference used by the connector
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

// AssetAttribute is a discovered column on a table asset.
type AssetAttribute struct {
	ID                uuid.UUID
	AccountID         uuid.UUID
	ConnectionAssetID uuid.UUID
	Name              string
	DataType          string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         *time.Time
}

// Model is an abstract canonical entity (e.g. Customer). ParentModelID nil = root.
type Model struct {
	ID              uuid.UUID
	AccountID       uuid.UUID
	Name            string
	ParentModelID   *uuid.UUID
	Description     *string
	IsSystemDefined bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

// FieldRules are user-defined validation rules applied to a field during
// preview/materialization. All fields optional. A primary key (IsIdentityKey)
// implies NotNull + Unique regardless of these flags.
type FieldRules struct {
	NotNull bool     `json:"not_null,omitempty"`
	Unique  bool     `json:"unique,omitempty"`
	Min     *float64 `json:"min,omitempty"`     // number fields only
	Max     *float64 `json:"max,omitempty"`     // number fields only
	Regex   string   `json:"regex,omitempty"`   // string fields only
	Enum    []string `json:"enum,omitempty"`    // allowed values (string compare)
}

// ModelField is a typed field on a Model. DataType: string|date|boolean|number.
// IsIdentityKey=true marks it the primary key / drives identity resolution.
// Rules holds the user-defined validation constraints.
type ModelField struct {
	ID            uuid.UUID
	AccountID     uuid.UUID
	ModelID       uuid.UUID
	Name          string
	DataType      string
	IsRequired    bool
	IsIdentityKey *bool
	Rules         FieldRules
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
}

// FieldAttributeMapping links one ModelField to one physical AssetAttribute.
type FieldAttributeMapping struct {
	ID          uuid.UUID
	AccountID   uuid.UUID
	FieldID     uuid.UUID
	AttributeID uuid.UUID
	CreatedAt   time.Time
}

// CatalogMappingView is the enriched read model consumed by materialization.
// One row = one field→column mapping with everything needed to extract+load.
type CatalogMappingView struct {
	ID                uuid.UUID
	AccountID         uuid.UUID
	FieldID           uuid.UUID
	FieldName         string
	FieldDataType     string
	IsIdentityKey     *bool
	Rules             FieldRules
	AttributeID       uuid.UUID
	AttributeName     string
	AttributeDataType string
	AssetID           uuid.UUID
	AssetName         string
	AssetSchema       string
	AssetPath         string
	ConnectionID      uuid.UUID
	ConnectorType     string
	CreatedAt         time.Time
}

// AssetRelationship is a FK-style link between two assets of one connection:
// from_asset.from_column = to_asset.to_column. Drives multi-table join planning.
// The *Schema/*Table fields are resolved (joined) read-only helpers.
type AssetRelationship struct {
	ID           uuid.UUID
	AccountID    uuid.UUID
	ConnectionID uuid.UUID
	FromAssetID  uuid.UUID
	FromColumn   string
	ToAssetID    uuid.UUID
	ToColumn     string
	CreatedAt    time.Time
	FromSchema   string
	FromTable    string
	ToSchema     string
	ToTable      string
}

// ModelSyncTarget records where a model's materialized output currently lives.
type ModelSyncTarget struct {
	ID                uuid.UUID
	ModelID           uuid.UUID
	TargetConnectionID uuid.UUID
	TargetSchema      string
	TargetTable       string
	IdentityKey       string
	MaterializedAs    string // "table" | "view"
	SyncedAt          time.Time
}

// ModelSchedule stores an auto-refresh schedule for a materialized model.
// When enabled the background scheduler calls MaterializeModel every IntervalSeconds.
type ModelSchedule struct {
	ID                  uuid.UUID
	ModelID             uuid.UUID
	IntervalSeconds     int
	Enabled             bool
	LastRunAt           *time.Time
	NextRunAt           time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	LastRunRowsUpserted *int
	LastRunRowsRejected *int
	PrevRunRowsUpserted *int
	LastRunError        *string
}
