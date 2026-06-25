ALTER TABLE model_schedules
  ADD COLUMN IF NOT EXISTS last_run_rows_upserted INT,
  ADD COLUMN IF NOT EXISTS last_run_rows_rejected INT,
  ADD COLUMN IF NOT EXISTS prev_run_rows_upserted INT,
  ADD COLUMN IF NOT EXISTS last_run_error         TEXT;
