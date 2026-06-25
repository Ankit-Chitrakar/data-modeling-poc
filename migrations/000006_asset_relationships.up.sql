-- Foreign-key style relationships between two assets of the SAME connection.
-- Meaning: from_asset.from_column = to_asset.to_column  (LEFT JOIN to).
-- Used by the engine to plan multi-table joins so a model field can be sourced
-- from a related table (e.g. allocations -> projects -> clients).
CREATE TABLE IF NOT EXISTS asset_relationships (
    id            UUID PRIMARY KEY,
    account_id    UUID NOT NULL REFERENCES accounts(id),
    connection_id UUID NOT NULL REFERENCES connections(id),
    from_asset_id UUID NOT NULL REFERENCES connection_assets(id),
    from_column   TEXT NOT NULL,
    to_asset_id   UUID NOT NULL REFERENCES connection_assets(id),
    to_column     TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (from_asset_id, from_column, to_asset_id, to_column)
);
CREATE INDEX IF NOT EXISTS idx_asset_rel_connection ON asset_relationships(connection_id);
