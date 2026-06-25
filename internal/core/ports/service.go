package ports

import (
	"context"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/google/uuid"
)

type ConnectionService interface {
	CreateConnection(ctx context.Context, req *dto.CreateConnectionRequest) (*domain.Connection, error)
	GetConnection(ctx context.Context, id uuid.UUID) (*domain.Connection, error)
	ListConnections(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Connection, error)
	DeleteConnection(ctx context.Context, id uuid.UUID) error
	TestConnectionByID(ctx context.Context, id uuid.UUID) (*dto.TestConnectionResponse, error)
}

// SyncResult is the aggregate output of a discovery pass.
type SyncResult struct {
	TableCount int
	AttrCount  int
	Assets     []*domain.ConnectionAsset
}

type ConnectionAssetService interface {
	SyncAll(ctx context.Context, connectionID uuid.UUID) (*SyncResult, error)
	ListAssets(ctx context.Context, connectionID uuid.UUID) ([]*domain.ConnectionAsset, error)
	ListAttributes(ctx context.Context, connectionAssetID uuid.UUID) ([]*domain.AssetAttribute, error)
	PreviewTable(ctx context.Context, connectionID uuid.UUID, schema, table string) ([]map[string]interface{}, error)
	UploadCSV(ctx context.Context, connectionID uuid.UUID, filename string, data []byte) (*SyncResult, error)
	CreateRelationship(ctx context.Context, req *dto.CreateAssetRelationshipRequest) (*domain.AssetRelationship, error)
	ListRelationships(ctx context.Context, connectionID uuid.UUID) ([]*domain.AssetRelationship, error)
	DeleteRelationship(ctx context.Context, id uuid.UUID) error
}

type ModelService interface {
	CreateModel(ctx context.Context, req *dto.CreateModelRequest) (*domain.Model, error)
	GetModel(ctx context.Context, id uuid.UUID) (*domain.Model, error)
	ListModels(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Model, error)
	UpdateModel(ctx context.Context, id uuid.UUID, req *dto.UpdateModelRequest) (*domain.Model, error)
	DeleteModel(ctx context.Context, id uuid.UUID) error
	CreateModelField(ctx context.Context, req *dto.CreateModelFieldRequest) (*domain.ModelField, error)
	GetModelField(ctx context.Context, id uuid.UUID) (*domain.ModelField, error)
	ListModelFieldsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.ModelField, error)
	UpdateModelField(ctx context.Context, id uuid.UUID, req *dto.UpdateModelFieldRequest) (*domain.ModelField, error)
	DeleteModelField(ctx context.Context, id uuid.UUID) error
}

type FieldAttributeMappingService interface {
	CreateMapping(ctx context.Context, req *dto.CreateFieldAttributeMappingRequest) (*domain.FieldAttributeMapping, error)
	DeleteMapping(ctx context.Context, id uuid.UUID) error
	ListMappingsByFieldID(ctx context.Context, fieldID uuid.UUID) ([]*domain.FieldAttributeMapping, error)
	GetCatalogByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.CatalogMappingView, error)
}

// ScheduleService manages auto-refresh schedules for materialized models.
type ScheduleService interface {
	UpsertSchedule(ctx context.Context, modelID uuid.UUID, req *dto.UpsertScheduleRequest) (*dto.ScheduleResponse, error)
	GetSchedule(ctx context.Context, modelID uuid.UUID) (*dto.ScheduleResponse, error)
	DeleteSchedule(ctx context.Context, modelID uuid.UUID) error
	// TriggerNow immediately runs the scheduled materialize for a model and returns
	// the updated schedule (with fresh run stats). Returns 404 if no schedule is set.
	TriggerNow(ctx context.Context, modelID uuid.UUID) (*dto.ScheduleResponse, error)
}

// MaterializationService runs the Extract→Load→Upsert pipeline into the target.
type MaterializationService interface {
	MaterializeModel(ctx context.Context, modelID uuid.UUID, req *dto.MaterializeRequest) (*dto.MaterializeResponse, error)
	// PreviewModel runs the merge in memory and returns rows + a validation report (no write).
	PreviewModel(ctx context.Context, modelID uuid.UUID, req *dto.PreviewRequest) (*dto.PreviewResponse, error)
	// BrowseMaterialized reads back paginated rows from a model's materialized table/view.
	BrowseMaterialized(ctx context.Context, modelID uuid.UUID, req *dto.MaterializedDataRequest) (*dto.MaterializedDataResponse, error)
	// GetMaterializedRecord returns the single output row whose identity_key equals identityValue.
	GetMaterializedRecord(ctx context.Context, modelID uuid.UUID, identityValue string) (*dto.MaterializedRecordResponse, error)
	// ListMaterializedOutputs lists every object written by materialization (to exclude from mappable sources).
	ListMaterializedOutputs(ctx context.Context) ([]dto.MaterializedOutput, error)
}
