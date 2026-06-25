package handler

import (
	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/appresponse"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ModelHandler struct {
	modelService ports.ModelService
}

func NewModelHandler(modelService ports.ModelService) *ModelHandler {
	return &ModelHandler{modelService: modelService}
}

func (h *ModelHandler) CreateModel(c *gin.Context) {
	var req dto.CreateModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	m, err := h.modelService.CreateModel(c.Request.Context(), &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.Created(c, modelToResponse(m))
}

func (h *ModelHandler) GetModel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	m, err := h.modelService.GetModel(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, modelToResponse(m))
}

func (h *ModelHandler) ListModels(c *gin.Context) {
	limit, offset := paginationParams(c)
	models, err := h.modelService.ListModels(c.Request.Context(), domain.DefaultAccountID, limit, offset)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.ModelResponse, len(models))
	for i, m := range models {
		resp[i] = modelToResponse(m)
	}
	appresponse.OKList(c, resp, appresponse.Meta{Limit: limit, Offset: offset})
}

func (h *ModelHandler) UpdateModel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.UpdateModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	m, err := h.modelService.UpdateModel(c.Request.Context(), id, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, modelToResponse(m))
}

func (h *ModelHandler) DeleteModel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	if err := h.modelService.DeleteModel(c.Request.Context(), id); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.NoContent(c)
}

func (h *ModelHandler) CreateModelField(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.CreateModelFieldRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	req.ModelID = modelID
	f, err := h.modelService.CreateModelField(c.Request.Context(), &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.Created(c, modelFieldToResponse(f))
}

func (h *ModelHandler) ListModelFields(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	fields, err := h.modelService.ListModelFieldsByModelID(c.Request.Context(), modelID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	resp := make([]*dto.ModelFieldResponse, len(fields))
	for i, f := range fields {
		resp[i] = modelFieldToResponse(f)
	}
	appresponse.OK(c, resp)
}

func (h *ModelHandler) GetModelField(c *gin.Context) {
	id, err := uuid.Parse(c.Param("field_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid field id"))
		return
	}
	f, err := h.modelService.GetModelField(c.Request.Context(), id)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, modelFieldToResponse(f))
}

func (h *ModelHandler) UpdateModelField(c *gin.Context) {
	id, err := uuid.Parse(c.Param("field_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid field id"))
		return
	}
	var req dto.UpdateModelFieldRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	f, err := h.modelService.UpdateModelField(c.Request.Context(), id, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, modelFieldToResponse(f))
}

func (h *ModelHandler) DeleteModelField(c *gin.Context) {
	id, err := uuid.Parse(c.Param("field_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid field id"))
		return
	}
	if err := h.modelService.DeleteModelField(c.Request.Context(), id); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.NoContent(c)
}
