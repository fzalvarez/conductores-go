-- internal/db/queries.sql
-- Minimal SQLC queries (starter)

-- name: GetDriverByID :one
SELECT
  id, iam_user_id, first_name, age_years, sex, nationality, availability_status, stars_score, created_at, updated_at
FROM drivers
WHERE id = $1;

-- name: GetDriverByIAMUserID :one
SELECT
  id, iam_user_id, first_name, age_years, sex, nationality, availability_status, stars_score, created_at, updated_at
FROM drivers
WHERE iam_user_id = $1;

-- name: UpsertDriver :one
INSERT INTO drivers (
  iam_user_id, first_name, age_years, sex, nationality, availability_status, stars_score
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (iam_user_id) DO UPDATE SET
  first_name = EXCLUDED.first_name,
  age_years = EXCLUDED.age_years,
  sex = EXCLUDED.sex,
  nationality = EXCLUDED.nationality,
  availability_status = EXCLUDED.availability_status,
  stars_score = EXCLUDED.stars_score,
  updated_at = now()
RETURNING id;

-- name: UpsertDriverPII :exec
INSERT INTO driver_pii (
  driver_id, email, phone, document_type, document_number, last_name
) VALUES (
  $1, $2, $3, $4, $5, $6
)
ON CONFLICT (driver_id) DO UPDATE SET
  email = EXCLUDED.email,
  phone = EXCLUDED.phone,
  document_type = EXCLUDED.document_type,
  document_number = EXCLUDED.document_number,
  last_name = EXCLUDED.last_name,
  updated_at = now();

-- name: GetDriverPII :one
SELECT driver_id, email, phone, document_type, document_number, last_name, created_at, updated_at
FROM driver_pii
WHERE driver_id = $1;

-- name: UpsertDriverProfile :exec
INSERT INTO driver_profile (
  driver_id, license_number, license_category, experience_years, background_notes, studies_text
) VALUES (
  $1, $2, $3, $4, $5, $6
)
ON CONFLICT (driver_id) DO UPDATE SET
  license_number = EXCLUDED.license_number,
  license_category = EXCLUDED.license_category,
  experience_years = EXCLUDED.experience_years,
  background_notes = EXCLUDED.background_notes,
  studies_text = EXCLUDED.studies_text,
  updated_at = now();

-- name: SearchDrivers :many
SELECT
  driver_id,
  first_name,
  age_years,
  sex,
  license_category,
  experience_years,
  availability_status,
  stars_score
FROM driver_search_index
WHERE
  ($1::text IS NULL OR sex = $1)
  AND ($2::int IS NULL OR age_years >= $2)
  AND ($3::int IS NULL OR age_years <= $3)
  AND ($4::text IS NULL OR license_category = $4)
  AND ($5::int IS NULL OR experience_years >= $5)
  AND ($6::text IS NULL OR availability_status = $6)
ORDER BY stars_score DESC, experience_years DESC, updated_at DESC
LIMIT $7 OFFSET $8;

-- name: LogPIIAccess :exec
INSERT INTO pii_access_logs (company_user_id, driver_id, action, ip, user_agent)
VALUES ($1, $2, $3, $4, $5);
