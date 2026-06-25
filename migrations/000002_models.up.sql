-- Abstract canonical models
CREATE TABLE IF NOT EXISTS models (
    id                UUID PRIMARY KEY,
    account_id        UUID NOT NULL REFERENCES accounts(id),
    name              TEXT NOT NULL,
    parent_model_id   UUID REFERENCES models(id),
    description       TEXT,
    is_system_defined BOOLEAN NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ,
    UNIQUE (account_id, name)
);
CREATE INDEX IF NOT EXISTS idx_models_parent ON models(parent_model_id) WHERE deleted_at IS NULL;

-- Typed fields on a model
CREATE TABLE IF NOT EXISTS model_fields (
    id              UUID PRIMARY KEY,
    account_id      UUID NOT NULL REFERENCES accounts(id),
    model_id        UUID NOT NULL REFERENCES models(id),
    name            TEXT NOT NULL,
    data_type       TEXT NOT NULL,
    is_required     BOOLEAN NOT NULL DEFAULT FALSE,
    is_identity_key BOOLEAN,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,
    UNIQUE (model_id, name)
);
CREATE INDEX IF NOT EXISTS idx_fields_model ON model_fields(model_id) WHERE deleted_at IS NULL;

-- Field → physical column mappings
CREATE TABLE IF NOT EXISTS field_attribute_mappings (
    id           UUID PRIMARY KEY,
    account_id   UUID NOT NULL REFERENCES accounts(id),
    field_id     UUID NOT NULL REFERENCES model_fields(id),
    attribute_id UUID NOT NULL REFERENCES asset_attributes(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (field_id, attribute_id)
);
CREATE INDEX IF NOT EXISTS idx_mappings_field ON field_attribute_mappings(field_id);

-- Where a model's gold table currently lives
CREATE TABLE IF NOT EXISTS model_sync_targets (
    id                 UUID PRIMARY KEY,
    model_id           UUID NOT NULL REFERENCES models(id),
    target_connection_id UUID NOT NULL REFERENCES connections(id),
    target_schema      TEXT NOT NULL,
    target_table       TEXT NOT NULL,
    identity_key       TEXT NOT NULL,
    synced_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (model_id, target_connection_id)
);
