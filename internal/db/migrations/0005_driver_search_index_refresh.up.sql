-- 0005_driver_search_index_refresh.up.sql
-- Keep driver_search_index in sync with drivers + driver_profile

CREATE OR REPLACE FUNCTION refresh_driver_search_index(p_driver_id uuid)
RETURNS void AS $$
BEGIN
  INSERT INTO driver_search_index (
    driver_id,
    age_years,
    sex,
    license_category,
    experience_years,
    availability_status,
    stars_score,
    updated_at
  )
  SELECT
    d.id,
    d.age_years,
    d.sex,
    p.license_category,
    COALESCE(p.experience_years, 0),
    d.availability_status,
    d.stars_score,
    now()
  FROM drivers d
  LEFT JOIN driver_profile p ON p.driver_id = d.id
  WHERE d.id = p_driver_id
  ON CONFLICT (driver_id) DO UPDATE SET
    age_years = EXCLUDED.age_years,
    sex = EXCLUDED.sex,
    license_category = EXCLUDED.license_category,
    experience_years = EXCLUDED.experience_years,
    availability_status = EXCLUDED.availability_status,
    stars_score = EXCLUDED.stars_score,
    updated_at = now();
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION trg_refresh_search_from_drivers()
RETURNS trigger AS $$
BEGIN
  PERFORM refresh_driver_search_index(NEW.id);
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION trg_refresh_search_from_profile()
RETURNS trigger AS $$
BEGIN
  PERFORM refresh_driver_search_index(NEW.driver_id);
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_refresh_search_from_drivers') THEN
    CREATE TRIGGER trg_refresh_search_from_drivers
    AFTER INSERT OR UPDATE ON drivers
    FOR EACH ROW EXECUTE FUNCTION trg_refresh_search_from_drivers();
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_refresh_search_from_profile') THEN
    CREATE TRIGGER trg_refresh_search_from_profile
    AFTER INSERT OR UPDATE ON driver_profile
    FOR EACH ROW EXECUTE FUNCTION trg_refresh_search_from_profile();
  END IF;
END $$;

-- Backfill (por si ya tienes drivers creados antes del trigger)
INSERT INTO driver_search_index (
  driver_id,
  age_years,
  sex,
  license_category,
  experience_years,
  availability_status,
  stars_score,
  updated_at
)
SELECT
  d.id,
  d.age_years,
  d.sex,
  p.license_category,
  COALESCE(p.experience_years, 0),
  d.availability_status,
  d.stars_score,
  now()
FROM drivers d
LEFT JOIN driver_profile p ON p.driver_id = d.id
ON CONFLICT (driver_id) DO UPDATE SET
  age_years = EXCLUDED.age_years,
  sex = EXCLUDED.sex,
  license_category = EXCLUDED.license_category,
  experience_years = EXCLUDED.experience_years,
  availability_status = EXCLUDED.availability_status,
  stars_score = EXCLUDED.stars_score,
  updated_at = now();
