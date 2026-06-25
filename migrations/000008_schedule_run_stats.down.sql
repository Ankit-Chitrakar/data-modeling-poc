ALTER TABLE model_schedules
  DROP COLUMN IF EXISTS last_run_rows_upserted,
  DROP COLUMN IF EXISTS last_run_rows_rejected,
  DROP COLUMN IF EXISTS prev_run_rows_upserted,
  DROP COLUMN IF EXISTS last_run_error;
