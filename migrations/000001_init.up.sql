-- Accounts (single default tenant in this POC)
CREATE TABLE IF NOT EXISTS accounts (
    id         UUID PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);

INSERT INTO accounts (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'default')
ON CONFLICT (id) DO NOTHING;

-- Connections: source data sources and gold targets
CREATE TABLE IF NOT EXISTS connections (
    id             UUID PRIMARY KEY,
    account_id     UUID NOT NULL REFERENCES accounts(id),
    name           TEXT NOT NULL,
    description    TEXT,
    connector_type TEXT NOT NULL,
    config         JSONB NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_connections_account ON connections(account_id) WHERE deleted_at IS NULL;

-- Discovered tables / CSV files
CREATE TABLE IF NOT EXISTS connection_assets (
    id            UUID PRIMARY KEY,
    account_id    UUID NOT NULL REFERENCES accounts(id),
    connection_id UUID NOT NULL REFERENCES connections(id),
    name          TEXT NOT NULL,
    asset_type    TEXT NOT NULL,
    schema_name   TEXT NOT NULL DEFAULT '',
    path          TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ,
    UNIQUE (connection_id, path)
);
CREATE INDEX IF NOT EXISTS idx_assets_connection ON connection_assets(connection_id) WHERE deleted_at IS NULL;

-- Discovered columns
CREATE TABLE IF NOT EXISTS asset_attributes (
    id                  UUID PRIMARY KEY,
    account_id          UUID NOT NULL REFERENCES accounts(id),
    connection_asset_id UUID NOT NULL REFERENCES connection_assets(id),
    name                TEXT NOT NULL,
    data_type           TEXT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,
    UNIQUE (connection_asset_id, name)
);
CREATE INDEX IF NOT EXISTS idx_attrs_asset ON asset_attributes(connection_asset_id) WHERE deleted_at IS NULL;
