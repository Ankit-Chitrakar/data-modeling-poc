package handler

import (
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/appresponse"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// PipelineHandler covers preview, materialization, and browsing the output.
type PipelineHandler struct {
	matSvc ports.MaterializationService
}

func NewPipelineHandler(matSvc ports.MaterializationService) *PipelineHandler {
	return &PipelineHandler{matSvc: matSvc}
}

// Materialize runs Extract→Load→Upsert for a model into the gold target.
// POST /api/v1/models/:model_id/materialize
func (h *PipelineHandler) Materialize(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.MaterializeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	result, err := h.matSvc.MaterializeModel(c.Request.Context(), modelID, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, result)
}

// Preview runs the in-memory merge and returns rows + a validation report.
// POST /api/v1/models/:model_id/preview
func (h *PipelineHandler) Preview(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.PreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// preview body is optional — tolerate an empty/missing body
		req = dto.PreviewRequest{}
	}
	resp, err := h.matSvc.PreviewModel(c.Request.Context(), modelID, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// BrowseMaterialized returns paginated rows from the model's materialized table/view.
// POST /api/v1/models/:model_id/data
func (h *PipelineHandler) BrowseMaterialized(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.MaterializedDataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req = dto.MaterializedDataRequest{} // body optional
	}
	resp, err := h.matSvc.BrowseMaterialized(c.Request.Context(), modelID, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// GetMaterializedRecord returns one output row by its identity value.
// GET /api/v1/models/:model_id/data/:identity_value
func (h *PipelineHandler) GetMaterializedRecord(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	identityValue := c.Param("identity_value")
	if identityValue == "" {
		apperrors.HandleError(c, apperrors.NewValidationError("identity_value is required"))
		return
	}
	resp, err := h.matSvc.GetMaterializedRecord(c.Request.Context(), modelID, identityValue)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// ListMaterializedOutputs lists every materialized object (so the UI can exclude
// them from mappable sources).
// GET /api/v1/materialized-outputs
func (h *PipelineHandler) ListMaterializedOutputs(c *gin.Context) {
	resp, err := h.matSvc.ListMaterializedOutputs(c.Request.Context())
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}
