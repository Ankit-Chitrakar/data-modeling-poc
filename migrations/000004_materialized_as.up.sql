-- Records whether a model was materialized as a physical table or a view.
ALTER TABLE model_sync_targets ADD COLUMN IF NOT EXISTS materialized_as TEXT NOT NULL DEFAULT 'table';
