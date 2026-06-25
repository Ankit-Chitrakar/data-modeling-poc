package ports

import (
	"context"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/google/uuid"
)

// ConnectionRepository persists data-source/gold connections.
type ConnectionRepository interface {
	CreateConnection(ctx context.Context, c *domain.Connection) (*domain.Connection, error)
	GetConnectionByID(ctx context.Context, id uuid.UUID) (*domain.Connection, error)
	ListConnections(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Connection, error)
	DeleteConnection(ctx context.Context, id uuid.UUID) error
}

// ConnectionAssetRepository persists discovered tables/columns.
type ConnectionAssetRepository interface {
	UpsertConnectionAsset(ctx context.Context, a *domain.ConnectionAsset) (*domain.ConnectionAsset, error)
	GetConnectionAssetByID(ctx context.Context, id uuid.UUID) (*domain.ConnectionAsset, error)
	ListConnectionAssets(ctx context.Context, connectionID uuid.UUID) ([]*domain.ConnectionAsset, error)
	UpsertAssetAttribute(ctx context.Context, attr *domain.AssetAttribute) (*domain.AssetAttribute, error)
	ListAssetAttributes(ctx context.Context, connectionAssetID uuid.UUID) ([]*domain.AssetAttribute, error)
	GetAssetAttributeByID(ctx context.Context, id uuid.UUID) (*domain.AssetAttribute, error)
	// PruneStaleAssets soft-deletes assets (+ their attributes) no longer in the source.
	PruneStaleAssets(ctx context.Context, connectionID uuid.UUID, keepPaths []string) (int, error)
	// PruneStaleAttributes soft-deletes columns of an asset no longer in the source.
	PruneStaleAttributes(ctx context.Context, connectionAssetID uuid.UUID, keepNames []string) error
}

// ModelRepository persists models and their fields.
type ModelRepository interface {
	CreateModel(ctx context.Context, m *domain.Model) (*domain.Model, error)
	GetModelByID(ctx context.Context, id uuid.UUID) (*domain.Model, error)
	ListModels(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Model, error)
	ListChildModels(ctx context.Context, parentModelID uuid.UUID) ([]*domain.Model, error)
	UpdateModel(ctx context.Context, m *domain.Model) (*domain.Model, error)
	DeleteModel(ctx context.Context, id uuid.UUID) error
	CreateModelField(ctx context.Context, f *domain.ModelField) (*domain.ModelField, error)
	GetModelFieldByID(ctx context.Context, id uuid.UUID) (*domain.ModelField, error)
	ListModelFieldsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.ModelField, error)
	UpdateModelField(ctx context.Context, f *domain.ModelField) (*domain.ModelField, error)
	DeleteModelField(ctx context.Context, id uuid.UUID) error
}

// FieldAttributeMappingRepository persists field→attribute links and the catalog view.
type FieldAttributeMappingRepository interface {
	CreateFieldAttributeMapping(ctx context.Context, m *domain.FieldAttributeMapping) (*domain.FieldAttributeMapping, error)
	DeleteFieldAttributeMapping(ctx context.Context, id uuid.UUID) error
	ListMappingsByFieldID(ctx context.Context, fieldID uuid.UUID) ([]*domain.FieldAttributeMapping, error)
	// GetCatalogMappingsByModelID returns enriched mappings for a model across ALL source connections.
	GetCatalogMappingsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.CatalogMappingView, error)
}

// AssetRelationshipRepository persists FK-style joins between assets.
type AssetRelationshipRepository interface {
	CreateAssetRelationship(ctx context.Context, r *domain.AssetRelationship) (*domain.AssetRelationship, error)
	ListAssetRelationshipsByConnection(ctx context.Context, connectionID uuid.UUID) ([]*domain.AssetRelationship, error)
	DeleteAssetRelationship(ctx context.Context, id uuid.UUID) error
}

// ModelSyncTargetRepository persists where a model's gold table lives.
type ModelSyncTargetRepository interface {
	UpsertModelSyncTarget(ctx context.Context, t *domain.ModelSyncTarget) error
	GetModelSyncTarget(ctx context.Context, modelID uuid.UUID) (*domain.ModelSyncTarget, error)
	ListAllModelSyncTargets(ctx context.Context) ([]*domain.ModelSyncTarget, error)
}

// ModelScheduleRepository persists auto-refresh schedules.
type ModelScheduleRepository interface {
	UpsertSchedule(ctx context.Context, s *domain.ModelSchedule) error
	GetSchedule(ctx context.Context, modelID uuid.UUID) (*domain.ModelSchedule, error)
	DeleteSchedule(ctx context.Context, modelID uuid.UUID) error
	// ListDueSchedules returns enabled schedules whose next_run_at <= now.
	ListDueSchedules(ctx context.Context, now time.Time) ([]*domain.ModelSchedule, error)
	// UpdateRunStats advances the schedule clock and records stats from the just-completed run.
	// Atomically shifts last_run_* values into prev_run_* before writing the new values.
	UpdateRunStats(ctx context.Context, modelID uuid.UUID, lastRunAt, nextRunAt time.Time, upserted, rejected int, runErr *string) error
}
