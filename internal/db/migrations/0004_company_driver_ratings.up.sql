-- 0004_company_driver_ratings.up.sql

CREATE TABLE IF NOT EXISTS company_driver_ratings (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  driver_id  uuid NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,

  stars int NOT NULL CHECK (stars BETWEEN 1 AND 5),

  updated_at timestamptz NOT NULL DEFAULT now(),

  PRIMARY KEY (company_id, driver_id)
);

CREATE INDEX IF NOT EXISTS idx_company_driver_ratings_driver
  ON company_driver_ratings(driver_id);

CREATE INDEX IF NOT EXISTS idx_company_driver_ratings_company
  ON company_driver_ratings(company_id);
