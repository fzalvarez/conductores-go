-- 0001_init_schema.up.sql
-- Conductores - Initial Schema (privacy-first + search-ready)

-- Extensions
CREATE EXTENSION IF NOT EXISTS pgcrypto; -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS citext;   -- case-insensitive email

-- =========
-- DRIVERS (NO PII)
-- =========
CREATE TABLE IF NOT EXISTS drivers (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  iam_user_id TEXT NOT NULL UNIQUE, -- comes from odin-iam (sub)

  first_name TEXT NOT NULL,
  age_years INT NOT NULL CHECK (age_years BETWEEN 18 AND 80),
  sex TEXT NULL CHECK (sex IN ('M','F','X') OR sex IS NULL),
  nationality TEXT NULL,

  availability_status TEXT NOT NULL DEFAULT 'available'
    CHECK (availability_status IN ('available','not_looking','open_to_offers')),

  stars_score NUMERIC(2,1) NOT NULL DEFAULT 0.0 CHECK (stars_score BETWEEN 0.0 AND 5.0),

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_drivers_age_years ON drivers(age_years);
CREATE INDEX IF NOT EXISTS idx_drivers_sex ON drivers(sex);
CREATE INDEX IF NOT EXISTS idx_drivers_availability ON drivers(availability_status);

-- =========
-- DRIVER PII (SENSITIVE)
-- =========
CREATE TABLE IF NOT EXISTS driver_pii (
  driver_id UUID PRIMARY KEY REFERENCES drivers(id) ON DELETE CASCADE,

  email CITEXT NOT NULL UNIQUE,
  phone TEXT NOT NULL,
  document_type TEXT NOT NULL CHECK (document_type IN ('dni','ce')),
  document_number TEXT NOT NULL UNIQUE,
  last_name TEXT NOT NULL,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========
-- DRIVER PROFILE (PROFESSIONAL)
-- =========
CREATE TABLE IF NOT EXISTS driver_profile (
  driver_id UUID PRIMARY KEY REFERENCES drivers(id) ON DELETE CASCADE,

  license_number TEXT NULL,
  license_category TEXT NULL,
  experience_years INT NOT NULL DEFAULT 0 CHECK (experience_years BETWEEN 0 AND 60),

  background_notes TEXT NULL,
  studies_text TEXT NULL,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_driver_profile_license_category ON driver_profile(license_category);
CREATE INDEX IF NOT EXISTS idx_driver_profile_experience_years ON driver_profile(experience_years);

-- =========
-- PUBLIC PROFILE (SHARE LINK + VISIBILITY)
-- =========
CREATE TABLE IF NOT EXISTS driver_public_profile (
  driver_id UUID PRIMARY KEY REFERENCES drivers(id) ON DELETE CASCADE,

  public_slug TEXT NOT NULL UNIQUE,
  is_public BOOLEAN NOT NULL DEFAULT FALSE,
  public_fields_mask JSONB NOT NULL DEFAULT '{}'::jsonb,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========
-- PROFILE VIEWS (COUNTER)
-- =========
CREATE TABLE IF NOT EXISTS driver_views (
  driver_id UUID PRIMARY KEY REFERENCES drivers(id) ON DELETE CASCADE,
  views_count BIGINT NOT NULL DEFAULT 0,
  last_viewed_at TIMESTAMPTZ NULL
);

-- =========
-- COMPANIES
-- =========
CREATE TABLE IF NOT EXISTS companies (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  ruc TEXT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS company_users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,

  iam_user_id TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL DEFAULT 'recruiter' CHECK (role IN ('admin','recruiter')),

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_company_users_company_id ON company_users(company_id);

-- =========
-- RECRUITING PIPELINE
-- =========
CREATE TABLE IF NOT EXISTS company_candidates (
  company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  driver_id UUID NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,

  status TEXT NOT NULL CHECK (status IN ('favorite','selected','hired','rejected')),
  notes TEXT NULL,

  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

  PRIMARY KEY (company_id, driver_id)
);

CREATE INDEX IF NOT EXISTS idx_company_candidates_status ON company_candidates(company_id, status);
CREATE INDEX IF NOT EXISTS idx_company_candidates_driver ON company_candidates(driver_id);

-- =========
-- COMPANY DRIVER RATINGS (required by handler_rating.go)
-- =========
CREATE TABLE IF NOT EXISTS company_driver_ratings (
  company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  driver_id  UUID NOT NULL REFERENCES drivers(id)   ON DELETE CASCADE,

  stars INT NOT NULL CHECK (stars BETWEEN 1 AND 5),

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

  PRIMARY KEY (company_id, driver_id)
);

CREATE INDEX IF NOT EXISTS idx_company_driver_ratings_driver_id ON company_driver_ratings(driver_id);

-- =========
-- DRIVER EXPORT LINKS (required by handler_export.go)
-- =========
CREATE TABLE IF NOT EXISTS driver_export_links (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  driver_id UUID NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,

  token_hash TEXT NOT NULL UNIQUE,
  format TEXT NOT NULL CHECK (format IN ('pdf','word')),
  expires_at TIMESTAMPTZ NOT NULL,

  last_used_at TIMESTAMPTZ NULL,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_driver_export_links_driver_id ON driver_export_links(driver_id);
CREATE INDEX IF NOT EXISTS idx_driver_export_links_expires_at ON driver_export_links(expires_at);

-- =========
-- SEARCH INDEX (DENORMALIZED, NO PII)
-- =========
CREATE TABLE IF NOT EXISTS driver_search_index (
  driver_id UUID PRIMARY KEY REFERENCES drivers(id) ON DELETE CASCADE,

  age_years INT NOT NULL,
  sex TEXT NULL,
  license_category TEXT NULL,
  experience_years INT NOT NULL DEFAULT 0,
  availability_status TEXT NOT NULL,
  stars_score NUMERIC(2,1) NOT NULL DEFAULT 0.0,

  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_search_age ON driver_search_index(age_years);
CREATE INDEX IF NOT EXISTS idx_search_sex ON driver_search_index(sex);
CREATE INDEX IF NOT EXISTS idx_search_license ON driver_search_index(license_category);
CREATE INDEX IF NOT EXISTS idx_search_experience ON driver_search_index(experience_years);
CREATE INDEX IF NOT EXISTS idx_search_availability ON driver_search_index(availability_status);
CREATE INDEX IF NOT EXISTS idx_search_combo_1 ON driver_search_index(license_category, availability_status, age_years);

-- =========
-- PII ACCESS LOGS (AUDIT)
-- - company_user_id nullable to support public export links
-- - token_hash for token-based exports
-- =========
CREATE TABLE IF NOT EXISTS pii_access_logs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

  company_user_id UUID NULL REFERENCES company_users(id) ON DELETE CASCADE,
  driver_id UUID NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,

  action TEXT NOT NULL CHECK (action IN ('view_contact','export_cv')),
  ip INET NULL,
  user_agent TEXT NULL,

  token_hash TEXT NULL,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_pii_access_logs_company_user ON pii_access_logs(company_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pii_access_logs_driver ON pii_access_logs(driver_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pii_access_logs_token_hash ON pii_access_logs(token_hash);

-- =========
-- UPDATED_AT trigger helper
-- =========
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DO $$
BEGIN
  -- drivers
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_drivers_updated_at') THEN
    CREATE TRIGGER trg_drivers_updated_at
    BEFORE UPDATE ON drivers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- driver_pii
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_driver_pii_updated_at') THEN
    CREATE TRIGGER trg_driver_pii_updated_at
    BEFORE UPDATE ON driver_pii
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- driver_profile
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_driver_profile_updated_at') THEN
    CREATE TRIGGER trg_driver_profile_updated_at
    BEFORE UPDATE ON driver_profile
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- driver_public_profile
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_driver_public_profile_updated_at') THEN
    CREATE TRIGGER trg_driver_public_profile_updated_at
    BEFORE UPDATE ON driver_public_profile
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- companies
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_companies_updated_at') THEN
    CREATE TRIGGER trg_companies_updated_at
    BEFORE UPDATE ON companies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- company_users
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_company_users_updated_at') THEN
    CREATE TRIGGER trg_company_users_updated_at
    BEFORE UPDATE ON company_users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- company_candidates
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_company_candidates_updated_at') THEN
    CREATE TRIGGER trg_company_candidates_updated_at
    BEFORE UPDATE ON company_candidates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- company_driver_ratings
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_company_driver_ratings_updated_at') THEN
    CREATE TRIGGER trg_company_driver_ratings_updated_at
    BEFORE UPDATE ON company_driver_ratings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- driver_export_links
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_driver_export_links_updated_at') THEN
    CREATE TRIGGER trg_driver_export_links_updated_at
    BEFORE UPDATE ON driver_export_links
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;

  -- driver_search_index
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_driver_search_index_updated_at') THEN
    CREATE TRIGGER trg_driver_search_index_updated_at
    BEFORE UPDATE ON driver_search_index
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;
END
$$;
