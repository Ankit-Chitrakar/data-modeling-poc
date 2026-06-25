-- One connection per name (among live connections). Prevents accidental duplicates;
-- a soft-deleted name can be reused.
CREATE UNIQUE INDEX IF NOT EXISTS uq_connections_account_name
  ON connections (account_id, name) WHERE deleted_at IS NULL;
