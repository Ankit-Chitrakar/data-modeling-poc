package handler

import (
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/appresponse"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type MappingHandler struct {
	svc ports.FieldAttributeMappingService
}

func NewMappingHandler(svc ports.FieldAttributeMappingService) *MappingHandler {
	return &MappingHandler{svc: svc}
}

func (h *MappingHandler) CreateMapping(c *gin.Context) {
	var req dto.CreateFieldAttributeMappingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	m, err := h.svc.CreateMapping(c.Request.Context(), &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.Created(c, mappingToResponse(m))
}

func (h *MappingHandler) DeleteMapping(c *gin.Context) {
	id, err := uuid.Parse(c.Param("mapping_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid mapping id"))
		return
	}
	if err := h.svc.DeleteMapping(c.Request.Context(), id); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.NoContent(c)
}

func (h *MappingHandler) ListMappingsByFieldID(c *gin.Context) {
	fieldID, err := uuid.Parse(c.Param("field_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid field id"))
		return
	}
	mappings, err := h.svc.ListMappingsByFieldID(c.Request.Context(), fieldID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.FieldAttributeMappingResponse, len(mappings))
	for i, m := range mappings {
		resp[i] = mappingToResponse(m)
	}
	appresponse.OK(c, resp)
}

func (h *MappingHandler) GetCatalogByModelID(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	views, err := h.svc.GetCatalogByModelID(c.Request.Context(), modelID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.CatalogMappingViewResponse, len(views))
	for i, v := range views {
		resp[i] = catalogToResponse(v)
	}
	appresponse.OK(c, resp)
}
