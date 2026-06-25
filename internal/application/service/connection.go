package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/connector"
	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

type ConnectionService struct {
	connRepo ports.ConnectionRepository
}

func NewConnectionService(connRepo ports.ConnectionRepository) ports.ConnectionService {
	return &ConnectionService{connRepo: connRepo}
}

func (s *ConnectionService) CreateConnection(ctx context.Context, req *dto.CreateConnectionRequest) (*domain.Connection, error) {
	if req.Name == "" {
		return nil, apperrors.NewValidationError("name is required")
	}
	if req.ConnectorType == "" {
		return nil, apperrors.NewValidationError("connector_type is required")
	}
	if len(req.Config) == 0 || !json.Valid(req.Config) {
		return nil, apperrors.NewValidationError("config must be valid JSON")
	}
	if _, err := connector.Get(req.ConnectorType); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := uuid.New()
	config := req.Config
	// Isolate each CSV connection to its own subfolder so uploads don't bleed
	// across connections. If the caller gave no explicit path, use the conn id.
	if req.ConnectorType == "csv" {
		var cfg map[string]interface{}
		if err := json.Unmarshal(config, &cfg); err != nil || cfg == nil {
			cfg = map[string]interface{}{}
		}
		if p, _ := cfg["path"].(string); strings.TrimSpace(p) == "" {
			cfg["path"] = id.String()
			if b, err := json.Marshal(cfg); err == nil {
				config = b
			}
		}
	}
	conn := &domain.Connection{
		ID:            id,
		AccountID:     domain.DefaultAccountID,
		Name:          req.Name,
		Description:   req.Description,
		ConnectorType: req.ConnectorType,
		Config:        config,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return s.connRepo.CreateConnection(ctx, conn)
}

func (s *ConnectionService) GetConnection(ctx context.Context, id uuid.UUID) (*domain.Connection, error) {
	return s.connRepo.GetConnectionByID(ctx, id)
}

func (s *ConnectionService) ListConnections(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Connection, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.connRepo.ListConnections(ctx, accountID, limit, offset)
}

func (s *ConnectionService) DeleteConnection(ctx context.Context, id uuid.UUID) error {
	if _, err := s.connRepo.GetConnectionByID(ctx, id); err != nil {
		return err
	}
	return s.connRepo.DeleteConnection(ctx, id)
}

func (s *ConnectionService) TestConnectionByID(ctx context.Context, id uuid.UUID) (*dto.TestConnectionResponse, error) {
	conn, err := s.connRepo.GetConnectionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := connector.Get(conn.ConnectorType)
	if err != nil {
		return nil, err
	}
	if err := c.Test(ctx, conn.Config); err != nil {
		return nil, apperrors.NewValidationError("connection test failed: " + err.Error())
	}
	return &dto.TestConnectionResponse{Success: true, Message: "connection test passed"}, nil
}
