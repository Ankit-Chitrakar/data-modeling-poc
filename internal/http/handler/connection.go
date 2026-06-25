package handler

import (
	"io"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/appresponse"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxCSVUploadBytes = 32 << 20 // 32 MiB

type ConnectionHandler struct {
	connService  ports.ConnectionService
	assetService ports.ConnectionAssetService
}

func NewConnectionHandler(connService ports.ConnectionService, assetService ports.ConnectionAssetService) *ConnectionHandler {
	return &ConnectionHandler{connService: connService, assetService: assetService}
}

func (h *ConnectionHandler) CreateConnection(c *gin.Context) {
	var req dto.CreateConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	conn, err := h.connService.CreateConnection(c.Request.Context(), &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.Created(c, connectionToResponse(conn))
}

func (h *ConnectionHandler) GetConnection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	conn, err := h.connService.GetConnection(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, connectionToResponse(conn))
}

func (h *ConnectionHandler) ListConnections(c *gin.Context) {
	limit, offset := paginationParams(c)
	conns, err := h.connService.ListConnections(c.Request.Context(), domain.DefaultAccountID, limit, offset)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.ConnectionResponse, len(conns))
	for i, conn := range conns {
		resp[i] = connectionToResponse(conn)
	}
	appresponse.OKList(c, resp, appresponse.Meta{Limit: limit, Offset: offset})
}

func (h *ConnectionHandler) DeleteConnection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	if err := h.connService.DeleteConnection(c.Request.Context(), id); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.NoContent(c)
}

func (h *ConnectionHandler) TestConnection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	result, err := h.connService.TestConnectionByID(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, result)
}

func (h *ConnectionHandler) SyncAll(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	result, err := h.assetService.SyncAll(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	assets := make([]*dto.ConnectionAssetResponse, len(result.Assets))
	for i, a := range result.Assets {
		assets[i] = assetToResponse(a)
	}
	appresponse.OK(c, dto.SyncAssetsResponse{
		ConnectionID:     id.String(),
		TablesSynced:     result.TableCount,
		AttributesSynced: result.AttrCount,
		Assets:           assets,
	})
}

// UploadCSV accepts a multipart `file` upload, saves it into the csv
// connection's directory, then re-syncs assets.
// POST /api/v1/connections/:connection_id/upload  (multipart/form-data)
func (h *ConnectionHandler) UploadCSV(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("multipart form field 'file' is required"))
		return
	}
	if fileHeader.Size > maxCSVUploadBytes {
		apperrors.HandleError(c, apperrors.NewValidationError("file too large (max 32 MiB)"))
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("cannot open uploaded file"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCSVUploadBytes))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("cannot read uploaded file"))
		return
	}

	result, err := h.assetService.UploadCSV(c.Request.Context(), id, fileHeader.Filename, data)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	assets := make([]*dto.ConnectionAssetResponse, len(result.Assets))
	for i, a := range result.Assets {
		assets[i] = assetToResponse(a)
	}
	appresponse.OK(c, dto.SyncAssetsResponse{
		ConnectionID:     id.String(),
		TablesSynced:     result.TableCount,
		AttributesSynced: result.AttrCount,
		Assets:           assets,
	})
}

func (h *ConnectionHandler) ListAssets(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	assets, err := h.assetService.ListAssets(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.ConnectionAssetResponse, len(assets))
	for i, a := range assets {
		resp[i] = assetToResponse(a)
	}
	appresponse.OK(c, resp)
}

// CreateRelationship links two assets of one connection (from.col = to.col).
// POST /api/v1/asset-relationships
func (h *ConnectionHandler) CreateRelationship(c *gin.Context) {
	var req dto.CreateAssetRelationshipRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	rel, err := h.assetService.CreateRelationship(c.Request.Context(), &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.Created(c, relationshipToResponse(rel))
}

// ListRelationships lists a connection's join relationships.
// GET /api/v1/connections/:connection_id/relationships
func (h *ConnectionHandler) ListRelationships(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	rels, err := h.assetService.ListRelationships(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.AssetRelationshipResponse, len(rels))
	for i, r := range rels {
		resp[i] = relationshipToResponse(r)
	}
	appresponse.OK(c, resp)
}

// DeleteRelationship removes a join relationship.
// DELETE /api/v1/asset-relationships/:relationship_id
func (h *ConnectionHandler) DeleteRelationship(c *gin.Context) {
	id, err := uuid.Parse(c.Param("relationship_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid relationship id"))
		return
	}
	if err := h.assetService.DeleteRelationship(c.Request.Context(), id); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.NoContent(c)
}

func (h *ConnectionHandler) ListAttributes(c *gin.Context) {
	assetID, err := uuid.Parse(c.Param("asset_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid asset id"))
		return
	}
	attrs, err := h.assetService.ListAttributes(c.Request.Context(), assetID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.AssetAttributeResponse, len(attrs))
	for i, a := range attrs {
		resp[i] = attributeToResponse(a)
	}
	appresponse.OK(c, resp)
}

func (h *ConnectionHandler) PreviewTable(c *gin.Context) {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid connection id"))
		return
	}
	schema := c.Query("schema")
	table := c.Query("table")
	if table == "" {
		apperrors.HandleError(c, apperrors.NewValidationError("table query parameter is required"))
		return
	}
	data, err := h.assetService.PreviewTable(c.Request.Context(), id, schema, table)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, data)
}
