package service

import (
	"context"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

type ModelService struct {
	modelRepo ports.ModelRepository
}

func NewModelService(modelRepo ports.ModelRepository) ports.ModelService {
	return &ModelService{modelRepo: modelRepo}
}

func (s *ModelService) CreateModel(ctx context.Context, req *dto.CreateModelRequest) (*domain.Model, error) {
	if req.Name == "" {
		return nil, apperrors.NewValidationError("name is required")
	}
	if req.ParentModelID != nil {
		if _, err := s.modelRepo.GetModelByID(ctx, *req.ParentModelID); err != nil {
			return nil, apperrors.NewValidationError("parent_model_id does not exist")
		}
	}
	now := time.Now().UTC()
	return s.modelRepo.CreateModel(ctx, &domain.Model{
		ID:              uuid.New(),
		AccountID:       domain.DefaultAccountID,
		Name:            req.Name,
		ParentModelID:   req.ParentModelID,
		Description:     req.Description,
		IsSystemDefined: false,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
}

func (s *ModelService) GetModel(ctx context.Context, id uuid.UUID) (*domain.Model, error) {
	return s.modelRepo.GetModelByID(ctx, id)
}

func (s *ModelService) ListModels(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Model, error) {
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.modelRepo.ListModels(ctx, accountID, limit, offset)
}

func (s *ModelService) UpdateModel(ctx context.Context, id uuid.UUID, req *dto.UpdateModelRequest) (*domain.Model, error) {
	if req.Name == "" {
		return nil, apperrors.NewValidationError("name is required")
	}
	m, err := s.modelRepo.GetModelByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.IsSystemDefined {
		return nil, apperrors.NewForbiddenError("system-defined models cannot be modified")
	}
	m.Name = req.Name
	m.Description = req.Description
	m.UpdatedAt = time.Now().UTC()
	return s.modelRepo.UpdateModel(ctx, m)
}

func (s *ModelService) DeleteModel(ctx context.Context, id uuid.UUID) error {
	m, err := s.modelRepo.GetModelByID(ctx, id)
	if err != nil {
		return err
	}
	if m.IsSystemDefined {
		return apperrors.NewForbiddenError("system-defined models cannot be deleted")
	}
	return s.modelRepo.DeleteModel(ctx, id)
}

// ── ModelField ─────────────────────────────────────────────────────────────

func (s *ModelService) CreateModelField(ctx context.Context, req *dto.CreateModelFieldRequest) (*domain.ModelField, error) {
	if req.Name == "" {
		return nil, apperrors.NewValidationError("name is required")
	}
	if !validDataTypes[req.DataType] {
		return nil, apperrors.NewValidationError("data_type must be one of: string, date, boolean, number")
	}
	if err := validateIdentifier(req.Name, "field name"); err != nil {
		return nil, err // field names become gold column names → must be SQL-safe
	}
	m, err := s.modelRepo.GetModelByID(ctx, req.ModelID)
	if err != nil {
		return nil, err
	}
	if m.IsSystemDefined {
		return nil, apperrors.NewForbiddenError("cannot add fields to a system-defined model")
	}
	rules, err := normalizeFieldRules(req.Rules, req.DataType)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return s.modelRepo.CreateModelField(ctx, &domain.ModelField{
		ID:            uuid.New(),
		AccountID:     domain.DefaultAccountID,
		ModelID:       req.ModelID,
		Name:          req.Name,
		DataType:      req.DataType,
		IsRequired:    req.IsRequired,
		IsIdentityKey: req.IsIdentityKey,
		Rules:         rules,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
}

func (s *ModelService) GetModelField(ctx context.Context, id uuid.UUID) (*domain.ModelField, error) {
	return s.modelRepo.GetModelFieldByID(ctx, id)
}

func (s *ModelService) ListModelFieldsByModelID(ctx context.Context, modelID uuid.UUID) ([]*domain.ModelField, error) {
	return s.modelRepo.ListModelFieldsByModelID(ctx, modelID)
}

func (s *ModelService) UpdateModelField(ctx context.Context, id uuid.UUID, req *dto.UpdateModelFieldRequest) (*domain.ModelField, error) {
	if req.Name == "" {
		return nil, apperrors.NewValidationError("name is required")
	}
	if !validDataTypes[req.DataType] {
		return nil, apperrors.NewValidationError("data_type must be one of: string, date, boolean, number")
	}
	if err := validateIdentifier(req.Name, "field name"); err != nil {
		return nil, err
	}
	rules, err := normalizeFieldRules(req.Rules, req.DataType)
	if err != nil {
		return nil, err
	}
	f, err := s.modelRepo.GetModelFieldByID(ctx, id)
	if err != nil {
		return nil, err
	}
	f.Name = req.Name
	f.DataType = req.DataType
	f.IsRequired = req.IsRequired
	f.IsIdentityKey = req.IsIdentityKey
	f.Rules = rules
	f.UpdatedAt = time.Now().UTC()
	return s.modelRepo.UpdateModelField(ctx, f)
}

func (s *ModelService) DeleteModelField(ctx context.Context, id uuid.UUID) error {
	if _, err := s.modelRepo.GetModelFieldByID(ctx, id); err != nil {
		return err
	}
	return s.modelRepo.DeleteModelField(ctx, id)
}
