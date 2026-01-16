-- 0001_init_schema.down.sql

-- Triggers
DROP TRIGGER IF EXISTS trg_driver_search_index_updated_at ON driver_search_index;
DROP TRIGGER IF EXISTS trg_company_driver_ratings_updated_at ON company_driver_ratings;
DROP TRIGGER IF EXISTS trg_company_candidates_updated_at ON company_candidates;
DROP TRIGGER IF EXISTS trg_company_users_updated_at ON company_users;
DROP TRIGGER IF EXISTS trg_companies_updated_at ON companies;
DROP TRIGGER IF EXISTS trg_driver_public_profile_updated_at ON driver_public_profile;
DROP TRIGGER IF EXISTS trg_driver_profile_updated_at ON driver_profile;
DROP TRIGGER IF EXISTS trg_driver_pii_updated_at ON driver_pii;
DROP TRIGGER IF EXISTS trg_drivers_updated_at ON drivers;

-- Function
DROP FUNCTION IF EXISTS set_updated_at();

-- Tables (reverse order)
DROP TABLE IF EXISTS pii_access_logs;
DROP TABLE IF EXISTS driver_search_index;
DROP TABLE IF EXISTS company_driver_ratings;
DROP TABLE IF EXISTS company_candidates;
DROP TABLE IF EXISTS company_users;
DROP TABLE IF EXISTS companies;
DROP TABLE IF EXISTS driver_views;
DROP TABLE IF EXISTS driver_public_profile;
DROP TABLE IF EXISTS driver_profile;
DROP TABLE IF EXISTS driver_pii;
DROP TABLE IF EXISTS drivers;

-- Extensiones: normalmente NO se dropean en down (pueden ser compartidas)
-- DROP EXTENSION IF EXISTS citext;
-- DROP EXTENSION IF EXISTS pgcrypto;
