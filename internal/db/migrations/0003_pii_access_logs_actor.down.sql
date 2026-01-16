-- 0003_pii_access_logs_actor.down.sql

DROP INDEX IF EXISTS idx_pii_access_logs_token_hash;

ALTER TABLE pii_access_logs
  DROP CONSTRAINT IF EXISTS chk_pii_access_logs_actor;

ALTER TABLE pii_access_logs
  DROP COLUMN IF EXISTS token_hash;

-- OJO: si ya hay filas con NULL, esto fallará al hacer rollback.
ALTER TABLE pii_access_logs
  ALTER COLUMN company_user_id SET NOT NULL;
