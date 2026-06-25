-- Per-field validation rules set dynamically by the end user.
-- Shape (all keys optional):
--   { "not_null": true, "unique": true, "min": 0, "max": 1000,
--     "regex": "^[A-Z]{2}\\d+$", "enum": ["active","churned"] }
-- is_identity_key already marks the primary key; a PK implies not_null + unique.
ALTER TABLE model_fields ADD COLUMN IF NOT EXISTS rules JSONB NOT NULL DEFAULT '{}'::jsonb;
