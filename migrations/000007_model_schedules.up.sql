-- Stores auto-refresh schedules for materialized models.
-- When enabled, the background scheduler re-runs MaterializeModel every interval_seconds.
CREATE TABLE IF NOT EXISTS model_schedules (
    id               UUID PRIMARY KEY,
    model_id         UUID NOT NULL UNIQUE REFERENCES models(id) ON DELETE CASCADE,
    interval_seconds INT NOT NULL CHECK (interval_seconds > 0),
    enabled          BOOL NOT NULL DEFAULT TRUE,
    last_run_at      TIMESTAMPTZ,
    next_run_at      TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Index for the scheduler's "what is due now?" poll.
CREATE INDEX IF NOT EXISTS idx_model_schedules_due ON model_schedules(next_run_at) WHERE enabled = TRUE;
