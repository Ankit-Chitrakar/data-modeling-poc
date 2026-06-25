package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/connector"
	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

type ConnectionAssetService struct {
	connRepo   ports.ConnectionRepository
	assetRepo  ports.ConnectionAssetRepository
	relRepo    ports.AssetRelationshipRepository
	csvBaseDir string
}

func NewConnectionAssetService(connRepo ports.ConnectionRepository, assetRepo ports.ConnectionAssetRepository, relRepo ports.AssetRelationshipRepository, csvBaseDir string) ports.ConnectionAssetService {
	return &ConnectionAssetService{connRepo: connRepo, assetRepo: assetRepo, relRepo: relRepo, csvBaseDir: csvBaseDir}
}

// CreateRelationship links two assets of one connection (from.col = to.col).
func (s *ConnectionAssetService) CreateRelationship(ctx context.Context, req *dto.CreateAssetRelationshipRequest) (*domain.AssetRelationship, error) {
	from, err := s.assetRepo.GetConnectionAssetByID(ctx, req.FromAssetID)
	if err != nil {
		return nil, err
	}
	to, err := s.assetRepo.GetConnectionAssetByID(ctx, req.ToAssetID)
	if err != nil {
		return nil, err
	}
	if from.ConnectionID != req.ConnectionID || to.ConnectionID != req.ConnectionID {
		return nil, apperrors.NewValidationError("both assets must belong to the given connection")
	}
	if from.ID == to.ID {
		return nil, apperrors.NewValidationError("from_asset and to_asset must differ")
	}
	return s.relRepo.CreateAssetRelationship(ctx, &domain.AssetRelationship{
		ID:           uuid.New(),
		AccountID:    domain.DefaultAccountID,
		ConnectionID: req.ConnectionID,
		FromAssetID:  req.FromAssetID,
		FromColumn:   req.FromColumn,
		ToAssetID:    req.ToAssetID,
		ToColumn:     req.ToColumn,
	})
}

func (s *ConnectionAssetService) ListRelationships(ctx context.Context, connectionID uuid.UUID) ([]*domain.AssetRelationship, error) {
	return s.relRepo.ListAssetRelationshipsByConnection(ctx, connectionID)
}

func (s *ConnectionAssetService) DeleteRelationship(ctx context.Context, id uuid.UUID) error {
	return s.relRepo.DeleteAssetRelationship(ctx, id)
}

// csvFilenameRe restricts uploaded filenames to a safe charset ending in .csv.
var csvFilenameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+\.csv$`)

// UploadCSV writes an uploaded file into a csv connection's directory (confined
// to the CSV base dir), then re-discovers assets so the new file is queryable.
func (s *ConnectionAssetService) UploadCSV(ctx context.Context, connectionID uuid.UUID, filename string, data []byte) (*ports.SyncResult, error) {
	conn, err := s.connRepo.GetConnectionByID(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if conn.ConnectorType != "csv" {
		return nil, apperrors.NewValidationError("connection is not a csv source")
	}

	name := filepath.Base(strings.TrimSpace(filename))
	if !strings.HasSuffix(strings.ToLower(name), ".csv") {
		name += ".csv"
	}
	if !csvFilenameRe.MatchString(name) {
		return nil, apperrors.NewValidationError("invalid filename: use letters, digits, '.', '_', '-' and a .csv extension")
	}

	var cfg struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(conn.Config, &cfg)
	if cfg.Path == "" {
		cfg.Path = "."
	}

	base := filepath.Clean(s.csvBaseDir)
	dir := filepath.Join(base, filepath.Clean("/"+cfg.Path))
	if !strings.HasPrefix(dir, base) {
		return nil, apperrors.NewValidationError("csv: path escapes base directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, apperrors.NewInternalError("failed to create csv directory", err)
	}

	dest := filepath.Join(dir, name)
	if !strings.HasPrefix(dest, base) {
		return nil, apperrors.NewValidationError("csv: file escapes base directory")
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return nil, apperrors.NewInternalError("failed to write csv file", err)
	}

	// Re-discover so the uploaded file shows up as an asset immediately.
	return s.SyncAll(ctx, connectionID)
}

// SyncAll discovers every table and its columns from the source and upserts them.
func (s *ConnectionAssetService) SyncAll(ctx context.Context, connectionID uuid.UUID) (*ports.SyncResult, error) {
	conn, err := s.connRepo.GetConnectionByID(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	mc, err := connector.GetMetadata(conn.ConnectorType)
	if err != nil {
		return nil, err
	}

	tables, err := mc.ListTables(ctx, conn.Config)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	result := &ports.SyncResult{}
	livePaths := make([]string, 0, len(tables))

	for _, t := range tables {
		path := t.Name
		if t.Schema != "" {
			path = t.Schema + "." + t.Name
		}
		livePaths = append(livePaths, path)
		asset, err := s.assetRepo.UpsertConnectionAsset(ctx, &domain.ConnectionAsset{
			ID:           uuid.New(),
			AccountID:    conn.AccountID,
			ConnectionID: conn.ID,
			Name:         t.Name,
			AssetType:    "table",
			SchemaName:   t.Schema,
			Path:         path,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if err != nil {
			return nil, err
		}
		result.Assets = append(result.Assets, asset)
		result.TableCount++

		cols, err := mc.GetSchema(ctx, conn.Config, t)
		if err != nil {
			return nil, err
		}
		liveCols := make([]string, 0, len(cols))
		for _, col := range cols {
			liveCols = append(liveCols, col.Name)
			if _, err := s.assetRepo.UpsertAssetAttribute(ctx, &domain.AssetAttribute{
				ID:                uuid.New(),
				AccountID:         conn.AccountID,
				ConnectionAssetID: asset.ID,
				Name:              col.Name,
				DataType:          col.DataType,
				CreatedAt:         now,
				UpdatedAt:         now,
			}); err != nil {
				return nil, err
			}
			result.AttrCount++
		}
		// Drop columns that vanished from this table since the last sync.
		if err := s.assetRepo.PruneStaleAttributes(ctx, asset.ID, liveCols); err != nil {
			return nil, err
		}
	}

	// Drop tables that vanished from the source since the last sync, so the
	// discovered set always mirrors the live database (handles dropped tables/views).
	if _, err := s.assetRepo.PruneStaleAssets(ctx, conn.ID, livePaths); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ConnectionAssetService) ListAssets(ctx context.Context, connectionID uuid.UUID) ([]*domain.ConnectionAsset, error) {
	return s.assetRepo.ListConnectionAssets(ctx, connectionID)
}

func (s *ConnectionAssetService) ListAttributes(ctx context.Context, connectionAssetID uuid.UUID) ([]*domain.AssetAttribute, error) {
	return s.assetRepo.ListAssetAttributes(ctx, connectionAssetID)
}

func (s *ConnectionAssetService) PreviewTable(ctx context.Context, connectionID uuid.UUID, schema, table string) ([]map[string]interface{}, error) {
	conn, err := s.connRepo.GetConnectionByID(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	mc, err := connector.GetMetadata(conn.ConnectorType)
	if err != nil {
		return nil, err
	}
	return mc.Preview(ctx, conn.Config, connector.TableRef{Schema: schema, Name: table}, 10)
}
