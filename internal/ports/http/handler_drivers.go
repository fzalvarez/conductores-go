package http

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DriverHandler struct {
	Store *postgres.Store
}

type UpsertMeDriverRequest struct {
	// Driver (non-PII)
	FirstName          string  `json:"first_name"`
	AgeYears           int     `json:"age_years"`
	Sex                *string `json:"sex,omitempty"` // "M"|"F"|"X"
	Nationality        *string `json:"nationality,omitempty"`
	AvailabilityStatus *string `json:"availability_status,omitempty"` // available|not_looking|open_to_offers

	// PII
	LastName       string `json:"last_name"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
	DocumentType   string `json:"document_type"`   // dni|ce
	DocumentNumber string `json:"document_number"` // unique

	// Professional profile
	LicenseNumber   *string `json:"license_number,omitempty"`
	LicenseCategory *string `json:"license_category,omitempty"`
	ExperienceYears *int    `json:"experience_years,omitempty"`
	BackgroundNotes *string `json:"background_notes,omitempty"`
	StudiesText     *string `json:"studies_text,omitempty"`
}

type UpsertMyPublicProfileRequest struct {
	PublicSlug       *string        `json:"public_slug,omitempty"`        // si no se envía, se genera
	IsPublic         *bool          `json:"is_public,omitempty"`          // default false si no existe
	PublicFieldsMask map[string]any `json:"public_fields_mask,omitempty"` // opcional (jsonb)
}

func RegisterDriverRoutes(r chi.Router, h *DriverHandler) {
	// Empresa: ver perfil profesional SIN PII
	r.Get("/drivers/{driverId}", h.GetDriverForCompany)

	// Conductor
	r.Route("/me", func(r chi.Router) {
		r.Put("/driver", h.UpsertMeDriver)
		r.Put("/public-profile", h.UpsertMyPublicProfile)
	})
}

// =========================
// PUT /api/v1/me/driver
// =========================
func (h *DriverHandler) UpsertMeDriver(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req UpsertMeDriverRequest
	if err := readJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Calculamos aquí para reusar en driver_search_index
	availability := "available"
	if req.AvailabilityStatus != nil && *req.AvailabilityStatus != "" {
		availability = *req.AvailabilityStatus
	}
	var sexVal any = nil
	if req.Sex != nil && *req.Sex != "" {
		sexVal = *req.Sex
	}

	ctx := r.Context()
	tx, err := h.Store.DB.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()

	driverID, err := upsertDriver(ctx, tx, p.IAMUserID, req, availability, sexVal)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	if err := upsertDriverPII(ctx, tx, driverID, req); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	licenseCategory, expYears, err := upsertDriverProfile(ctx, tx, driverID, req)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	// ✅ Sync denormalized search index (NO PII)
	if err := upsertDriverSearchIndex(ctx, tx, driverID, req.AgeYears, sexVal, licenseCategory, expYears, availability); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"driver_id": driverID,
	})
}

func upsertDriver(
	ctx context.Context,
	tx *sql.Tx,
	iamUserID string,
	req UpsertMeDriverRequest,
	availability string,
	sex any,
) (string, error) {
	var nat any = nil
	if req.Nationality != nil && *req.Nationality != "" {
		nat = *req.Nationality
	}

	const q = `
INSERT INTO drivers (iam_user_id, first_name, age_years, sex, nationality, availability_status, stars_score)
VALUES ($1, $2, $3, $4, $5, $6, 0.0)
ON CONFLICT (iam_user_id) DO UPDATE SET
  first_name = EXCLUDED.first_name,
  age_years = EXCLUDED.age_years,
  sex = EXCLUDED.sex,
  nationality = EXCLUDED.nationality,
  availability_status = EXCLUDED.availability_status,
  updated_at = now()
RETURNING id::text;
`
	var id string
	err := tx.QueryRowContext(ctx, q, iamUserID, req.FirstName, req.AgeYears, sex, nat, availability).Scan(&id)
	return id, err
}

func upsertDriverPII(ctx context.Context, tx *sql.Tx, driverID string, req UpsertMeDriverRequest) error {
	const q = `
INSERT INTO driver_pii (driver_id, email, phone, document_type, document_number, last_name)
VALUES ($1::uuid, $2, $3, $4, $5, $6)
ON CONFLICT (driver_id) DO UPDATE SET
  email = EXCLUDED.email,
  phone = EXCLUDED.phone,
  document_type = EXCLUDED.document_type,
  document_number = EXCLUDED.document_number,
  last_name = EXCLUDED.last_name,
  updated_at = now();
`
	_, err := tx.ExecContext(ctx, q, driverID, req.Email, req.Phone, req.DocumentType, req.DocumentNumber, req.LastName)
	return err
}

func upsertDriverProfile(
	ctx context.Context,
	tx *sql.Tx,
	driverID string,
	req UpsertMeDriverRequest,
) (licenseCategory any, expYears int, err error) {
	expYears = 0
	if req.ExperienceYears != nil {
		expYears = *req.ExperienceYears
	}
	licenseCategory = nullStr(req.LicenseCategory)

	const q = `
INSERT INTO driver_profile (driver_id, license_number, license_category, experience_years, background_notes, studies_text)
VALUES ($1::uuid, $2, $3, $4, $5, $6)
ON CONFLICT (driver_id) DO UPDATE SET
  license_number = EXCLUDED.license_number,
  license_category = EXCLUDED.license_category,
  experience_years = EXCLUDED.experience_years,
  background_notes = EXCLUDED.background_notes,
  studies_text = EXCLUDED.studies_text,
  updated_at = now();
`
	_, err = tx.ExecContext(ctx, q,
		driverID,
		nullStr(req.LicenseNumber),
		licenseCategory,
		expYears,
		nullStr(req.BackgroundNotes),
		nullStr(req.StudiesText),
	)
	return
}

func upsertDriverSearchIndex(
	ctx context.Context,
	tx *sql.Tx,
	driverID string,
	ageYears int,
	sex any,
	licenseCategory any,
	experienceYears int,
	availability string,
) error {
	// Mantener stars_score consistente con drivers (ya sea 0 o un promedio existente)
	const qStars = `SELECT stars_score FROM drivers WHERE id = $1::uuid LIMIT 1;`
	var starsScore float64
	if err := tx.QueryRowContext(ctx, qStars, driverID).Scan(&starsScore); err != nil {
		return err
	}

	const q = `
INSERT INTO driver_search_index (
  driver_id, age_years, sex, license_category, experience_years, availability_status, stars_score
)
VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)
ON CONFLICT (driver_id) DO UPDATE SET
  age_years = EXCLUDED.age_years,
  sex = EXCLUDED.sex,
  license_category = EXCLUDED.license_category,
  experience_years = EXCLUDED.experience_years,
  availability_status = EXCLUDED.availability_status,
  stars_score = EXCLUDED.stars_score,
  updated_at = now();
`
	_, err := tx.ExecContext(ctx, q, driverID, ageYears, sex, licenseCategory, experienceYears, availability, starsScore)
	return err
}

// =========================
// PUT /api/v1/me/public-profile
// =========================
func (h *DriverHandler) UpsertMyPublicProfile(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req UpsertMyPublicProfileRequest
	if err := readJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// obtener driver_id del usuario
	const qDriver = `SELECT id::text, first_name FROM drivers WHERE iam_user_id = $1 LIMIT 1;`
	var driverID, firstName string
	if err := h.Store.DB.QueryRowContext(r.Context(), qDriver, p.IAMUserID).Scan(&driverID, &firstName); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	isPublic := false
	if req.IsPublic != nil {
		isPublic = *req.IsPublic
	}

	slug := ""
	if req.PublicSlug != nil && *req.PublicSlug != "" {
		slug = normalizeSlug(*req.PublicSlug)
	} else {
		slug = generateSlug(firstName)
	}

	mask := any(nil)
	if req.PublicFieldsMask != nil {
		mask = req.PublicFieldsMask
	}

	const qUpsert = `
INSERT INTO driver_public_profile (driver_id, public_slug, is_public, public_fields_mask)
VALUES ($1::uuid, $2, $3, COALESCE($4::jsonb, '{}'::jsonb))
ON CONFLICT (driver_id) DO UPDATE SET
  public_slug = EXCLUDED.public_slug,
  is_public = EXCLUDED.is_public,
  public_fields_mask = EXCLUDED.public_fields_mask,
  updated_at = now();
`

	if _, err := h.Store.DB.ExecContext(r.Context(), qUpsert, driverID, slug, isPublic, mask); err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "public_slug already in use", http.StatusConflict)
			return
		}
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"driver_id":   driverID,
		"public_slug": slug,
		"is_public":   isPublic,
		"public_url":  "/p/" + slug,
	})
}

// =========================
// GET /api/v1/drivers/{driverId}
// Empresa ve perfil profesional SIN PII
// =========================
func (h *DriverHandler) GetDriverForCompany(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "company_admin", "company_recruiter") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	driverID := chi.URLParam(r, "driverId")
	if driverID == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	const q = `
SELECT
  d.id::text,
  d.first_name,
  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  p.license_number,
  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,
  p.background_notes,
  p.studies_text,

  pub.public_slug,
  pub.is_public,

  COALESCE(v.views_count, 0) AS views_count
FROM drivers d
LEFT JOIN driver_profile p ON p.driver_id = d.id
LEFT JOIN driver_public_profile pub ON pub.driver_id = d.id
LEFT JOIN driver_views v ON v.driver_id = d.id
WHERE d.id = $1::uuid
LIMIT 1;
`
	var (
		id           string
		firstName    string
		ageYears     int
		sex          *string
		nationality  *string
		availability string
		starsScore   float64

		licenseNumber   *string
		licenseCategory *string
		experienceYears int
		backgroundNotes *string
		studiesText     *string

		publicSlug *string
		isPublic   *bool

		viewsCount int64
	)

	if err := h.Store.DB.QueryRowContext(r.Context(), q, driverID).Scan(
		&id,
		&firstName,
		&ageYears,
		&sex,
		&nationality,
		&availability,
		&starsScore,
		&licenseNumber,
		&licenseCategory,
		&experienceYears,
		&backgroundNotes,
		&studiesText,
		&publicSlug,
		&isPublic,
		&viewsCount,
	); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// candidate status (opcional)
	const qCompany = `SELECT company_id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyID string
	_ = h.Store.DB.QueryRowContext(r.Context(), qCompany, p.IAMUserID).Scan(&companyID)

	var candStatus *string
	var candNotes *string
	if companyID != "" {
		const qCand = `
SELECT status, notes
FROM company_candidates
WHERE company_id = $1::uuid AND driver_id = $2::uuid
LIMIT 1;
`
		var s string
		var n *string
		if err := h.Store.DB.QueryRowContext(r.Context(), qCand, companyID, driverID).Scan(&s, &n); err == nil {
			candStatus = &s
			candNotes = n
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"driver": map[string]any{
			"id":                  id,
			"first_name":          firstName,
			"age_years":           ageYears,
			"sex":                 sex,
			"nationality":         nationality,
			"availability_status": availability,
			"stars_score":         starsScore,

			"license_number":   licenseNumber,
			"license_category": licenseCategory,
			"experience_years": experienceYears,
			"background_notes": backgroundNotes,
			"studies_text":     studiesText,

			"public_slug": publicSlug,
			"is_public":   isPublic,
			"views_count": viewsCount,
		},
		"candidate": map[string]any{
			"status": candStatus,
			"notes":  candNotes,
		},
	})
}

// --- helpers ---

func nullStr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func hasAnyRole(roles []string, want ...string) bool {
	if len(want) == 0 {
		return true
	}
	m := map[string]struct{}{}
	for _, r := range roles {
		m[r] = struct{}{}
	}
	for _, w := range want {
		if _, ok := m[w]; ok {
			return true
		}
	}
	return false
}

// --- slug helpers ---

func normalizeSlug(s string) string {
	out := make([]rune, 0, len(s))
	prevDash := false
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum {
			out = append(out, r)
			prevDash = false
			continue
		}
		if !prevDash {
			out = append(out, '-')
			prevDash = true
		}
	}
	for len(out) > 0 && out[0] == '-' {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == '-' {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return "perfil"
	}
	return string(out)
}

func generateSlug(firstName string) string {
	base := normalizeSlug(firstName)
	return base + "-" + randSuffix(6)
}

func randSuffix(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = alphabet[randomByte()%byte(len(alphabet))]
	}
	return string(b)
}

func randomByte() byte {
	var b [1]byte
	_, _ = rand.Read(b[:])
	return b[0]
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if pgErr, ok := err.(*pgconn.PgError); ok {
		return pgErr.Code == "23505"
	}
	return false
}
