package handler

import (
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/appresponse"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ScheduleHandler struct {
	svc ports.ScheduleService
}

func NewScheduleHandler(svc ports.ScheduleService) *ScheduleHandler {
	return &ScheduleHandler{svc: svc}
}

// UpsertSchedule creates or replaces the auto-refresh schedule for a model.
// PUT /api/v1/models/:model_id/schedule
func (h *ScheduleHandler) UpsertSchedule(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	var req dto.UpsertScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError(err.Error()))
		return
	}
	resp, err := h.svc.UpsertSchedule(c.Request.Context(), modelID, &req)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// GetSchedule returns the current schedule for a model (404 if none set).
// GET /api/v1/models/:model_id/schedule
func (h *ScheduleHandler) GetSchedule(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	resp, err := h.svc.GetSchedule(c.Request.Context(), modelID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// TriggerNow immediately runs one materialize cycle for the model and returns
// the updated schedule with fresh run stats. Useful for testing the schedule
// and for populating the row-delta badge without waiting for the next tick.
// POST /api/v1/models/:model_id/schedule/trigger
func (h *ScheduleHandler) TriggerNow(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	resp, err := h.svc.TriggerNow(c.Request.Context(), modelID)
	if err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, resp)
}

// DeleteSchedule removes the auto-refresh schedule for a model.
// DELETE /api/v1/models/:model_id/schedule
func (h *ScheduleHandler) DeleteSchedule(c *gin.Context) {
	modelID, err := uuid.Parse(c.Param("model_id"))
	if err != nil {
		apperrors.HandleError(c, apperrors.NewValidationError("invalid model id"))
		return
	}
	if err := h.svc.DeleteSchedule(c.Request.Context(), modelID); err != nil {
		apperrors.HandleError(c, err)
		return
	}
	appresponse.OK(c, gin.H{"deleted": true})
}
