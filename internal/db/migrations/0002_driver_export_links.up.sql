-- 0002_driver_export_links.up.sql

CREATE TABLE IF NOT EXISTS driver_export_links (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  driver_id      uuid NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,

  token_hash     text NOT NULL UNIQUE,
  format         text NOT NULL CHECK (format IN ('pdf','word')),

  expires_at     timestamptz NOT NULL,
  last_used_at   timestamptz NULL,

  created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_driver_export_links_driver_id
  ON driver_export_links(driver_id);

CREATE INDEX IF NOT EXISTS idx_driver_export_links_expires_at
  ON driver_export_links(expires_at);

ALTER TABLE driver_export_links
  ADD CONSTRAINT chk_driver_export_links_token_hash_len
  CHECK (length(token_hash) = 64);
