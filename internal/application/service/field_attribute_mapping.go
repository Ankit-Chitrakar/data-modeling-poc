package service

import (
	"context"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/google/uuid"
)

type FieldAttributeMappingService struct {
	repo      ports.FieldAttributeMappingRepository
	modelRepo ports.ModelRepository
	assetRepo ports.ConnectionAssetRepository
}

func NewFieldAttributeMappingService(
	repo ports.FieldAttributeMappingRepository,
	modelRepo ports.ModelRepository,
	assetRepo ports.ConnectionAssetRepository,
) ports.FieldAttributeMappingService {
	return &FieldAttributeMappingService{repo: repo, modelRepo: modelRepo, assetRepo: assetRepo}
}

func (s *FieldAttributeMappingService) CreateMapping(ctx context.Context, req *dto.CreateFieldAttributeMappingRequest) (*domain.FieldAttributeMapping, error) {
	// Validate both ends exist before linking.
	if _, err := s.modelRepo.GetModelFieldByID(ctx, req.FieldID); err != nil {
		return nil, err
	}
	if _, err := s.assetRepo.GetAssetAttributeByID(ctx, req.AttributeID); err != nil {
		return nil, err
	}
	return s.repo.CreateFieldAttributeMapping(ctx, &domain.FieldAttributeMapping{
		ID:          uuid.New(),
		AccountID:   domain.DefaultAccountID,
		FieldID:     req.FieldID,
		AttributeID: req.AttributeID,
	})
}

func (s *FieldAttributeMappingService) DeleteMapping(ctx context.Context, id uuid.UUID) error {
	return s.repo.DeleteFieldAttributeMapping(ctx, id)
}

func (s *FieldAttributeMappingService) ListMappingsByFieldID(ctx context.Context, fieldID uuid.UUID) ([]*domain.FieldAttributeMapping, error) {
	return s.repo.ListMappingsByFieldID(ctx, fieldID)
}

func (s *FieldAttributeMappingService) GetCatalogByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.CatalogMappingView, error) {
	return s.repo.GetCatalogMappingsByModelID(ctx, modelID)
}
