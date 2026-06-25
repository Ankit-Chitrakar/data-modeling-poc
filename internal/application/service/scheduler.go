package service

import (
	"context"
	"log"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

var allowedIntervals = map[int]bool{
	1800:   true,
	3600:   true,
	86400:  true,
	604800: true,
}

type SchedulerService struct {
	scheduleRepo   ports.ModelScheduleRepository
	syncTargetRepo ports.ModelSyncTargetRepository
	matSvc         ports.MaterializationService
}

func NewSchedulerService(
	scheduleRepo ports.ModelScheduleRepository,
	syncTargetRepo ports.ModelSyncTargetRepository,
	matSvc ports.MaterializationService,
) *SchedulerService {
	return &SchedulerService{
		scheduleRepo:   scheduleRepo,
		syncTargetRepo: syncTargetRepo,
		matSvc:         matSvc,
	}
}

func (s *SchedulerService) UpsertSchedule(ctx context.Context, modelID uuid.UUID, req *dto.UpsertScheduleRequest) (*dto.ScheduleResponse, error) {
	if !allowedIntervals[req.IntervalSeconds] {
		return nil, apperrors.NewValidationError("interval_seconds must be 1800, 3600, 86400, or 604800")
	}
	sched := &domain.ModelSchedule{
		ID:              uuid.New(),
		ModelID:         modelID,
		IntervalSeconds: req.IntervalSeconds,
		Enabled:         true,
		NextRunAt:       time.Now().UTC().Add(time.Duration(req.IntervalSeconds) * time.Second),
	}
	if err := s.scheduleRepo.UpsertSchedule(ctx, sched); err != nil {
		return nil, err
	}
	saved, err := s.scheduleRepo.GetSchedule(ctx, modelID)
	if err != nil {
		return toScheduleResp(sched), nil
	}
	return toScheduleResp(saved), nil
}

func (s *SchedulerService) GetSchedule(ctx context.Context, modelID uuid.UUID) (*dto.ScheduleResponse, error) {
	sched, err := s.scheduleRepo.GetSchedule(ctx, modelID)
	if err != nil {
		return nil, err
	}
	return toScheduleResp(sched), nil
}

func (s *SchedulerService) DeleteSchedule(ctx context.Context, modelID uuid.UUID) error {
	return s.scheduleRepo.DeleteSchedule(ctx, modelID)
}

// TriggerNow runs a single materialize immediately (same logic as the background fire)
// and returns the updated ScheduleResponse with fresh run stats.
func (s *SchedulerService) TriggerNow(ctx context.Context, modelID uuid.UUID) (*dto.ScheduleResponse, error) {
	sched, err := s.scheduleRepo.GetSchedule(ctx, modelID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s.fire(ctx, sched, now)
	// Reload so the caller gets the stats written by fire().
	updated, err := s.scheduleRepo.GetSchedule(ctx, modelID)
	if err != nil {
		return toScheduleResp(sched), nil
	}
	return toScheduleResp(updated), nil
}

func (s *SchedulerService) Start(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	log.Println("[scheduler] started — polling every 30s")
	for {
		select {
		case <-ctx.Done():
			log.Println("[scheduler] stopped")
			return
		case t := <-ticker.C:
			s.runDue(ctx, t)
		}
	}
}

func (s *SchedulerService) runDue(ctx context.Context, now time.Time) {
	due, err := s.scheduleRepo.ListDueSchedules(ctx, now)
	if err != nil {
		log.Printf("[scheduler] list due error: %v", err)
		return
	}
	for _, sched := range due {
		s.fire(ctx, sched, now)
	}
}

func (s *SchedulerService) fire(ctx context.Context, sched *domain.ModelSchedule, now time.Time) {
	next := now.Add(time.Duration(sched.IntervalSeconds) * time.Second)

	target, err := s.syncTargetRepo.GetModelSyncTarget(ctx, sched.ModelID)
	if err != nil {
		log.Printf("[scheduler] model=%s no sync target (materialize manually first): %v", sched.ModelID, err)
		errStr := "no sync target — materialize at least once manually first"
		s.scheduleRepo.UpdateRunStats(ctx, sched.ModelID, now, next, 0, 0, &errStr) //nolint:errcheck
		return
	}

	req := &dto.MaterializeRequest{
		TargetConnectionID: target.TargetConnectionID,
		TargetSchema:       target.TargetSchema,
		TargetTable:        target.TargetTable,
		IdentityKey:        target.IdentityKey,
		MaterializedAs:     target.MaterializedAs,
	}

	resp, matErr := s.matSvc.MaterializeModel(ctx, sched.ModelID, req)

	var runErrStr *string
	var upserted, rejected int
	if matErr != nil {
		errMsg := matErr.Error()
		runErrStr = &errMsg
		log.Printf("[scheduler] model=%s materialize error: %v", sched.ModelID, matErr)
	} else {
		upserted = resp.RowsUpserted
		rejected = resp.RowsRejected
		log.Printf("[scheduler] model=%s refreshed → %s.%s written=%d rejected=%d",
			sched.ModelID, resp.TargetSchema, resp.TargetTable, upserted, rejected)
	}

	if err := s.scheduleRepo.UpdateRunStats(ctx, sched.ModelID, now, next, upserted, rejected, runErrStr); err != nil {
		log.Printf("[scheduler] model=%s update stats error: %v", sched.ModelID, err)
	}
}

func toScheduleResp(s *domain.ModelSchedule) *dto.ScheduleResponse {
	r := &dto.ScheduleResponse{
		ModelID:             s.ModelID.String(),
		IntervalSeconds:     s.IntervalSeconds,
		Enabled:             s.Enabled,
		NextRunAt:           s.NextRunAt.UTC().Format(time.RFC3339),
		CreatedAt:           s.CreatedAt.UTC().Format(time.RFC3339),
		LastRunRowsUpserted: s.LastRunRowsUpserted,
		LastRunRowsRejected: s.LastRunRowsRejected,
		PrevRunRowsUpserted: s.PrevRunRowsUpserted,
		LastRunError:        s.LastRunError,
	}
	if s.LastRunAt != nil {
		t := s.LastRunAt.UTC().Format(time.RFC3339)
		r.LastRunAt = &t
	}
	return r
}
