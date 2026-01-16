-- 0003_pii_access_logs_actor.up.sql

ALTER TABLE pii_access_logs
  ALTER COLUMN company_user_id DROP NOT NULL;

ALTER TABLE pii_access_logs
  ADD COLUMN IF NOT EXISTS token_hash text NULL;

-- Debe existir al menos un actor: company_user_id o token_hash
ALTER TABLE pii_access_logs
  ADD CONSTRAINT chk_pii_access_logs_actor
  CHECK (company_user_id IS NOT NULL OR token_hash IS NOT NULL);

CREATE INDEX IF NOT EXISTS idx_pii_access_logs_token_hash
  ON pii_access_logs(token_hash);
