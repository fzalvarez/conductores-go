package http

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"conductores/internal/adapters/storage/postgres"

	"github.com/go-chi/chi/v5"
)

type PublicProfileHandler struct {
	Store *postgres.Store
}

func RegisterPublicProfileRoutes(r chi.Router, h *PublicProfileHandler) {
	// Público (sin auth)
	r.Get("/p/{slug}", h.GetPublicProfileBySlug)
}

func (h *PublicProfileHandler) GetPublicProfileBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if slug == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	tx, err := h.Store.DB.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()

	// 1) Resolver slug -> driver + mask (solo si is_public = true)
	const qFind = `
SELECT
  d.id::text,
  d.first_name,
  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,
  p.license_category,
  COALESCE(p.experience_years, 0),
  p.studies_text,
  p.background_notes,
  pub.public_fields_mask
FROM driver_public_profile pub
JOIN drivers d ON d.id = pub.driver_id
LEFT JOIN driver_profile p ON p.driver_id = d.id
WHERE pub.public_slug = $1 AND pub.is_public = true
LIMIT 1;
`
	var (
		driverID        string
		firstName       string
		ageYears        int
		sex             *string
		nationality     *string
		availability    string
		starsScore      float64
		licenseCategory *string
		experienceYears int
		studiesText     *string
		backgroundNotes *string
		maskBytes       []byte
	)

	err = tx.QueryRowContext(ctx, qFind, slug).Scan(
		&driverID,
		&firstName,
		&ageYears,
		&sex,
		&nationality,
		&availability,
		&starsScore,
		&licenseCategory,
		&experienceYears,
		&studiesText,
		&backgroundNotes,
		&maskBytes,
	)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// 2) Incrementar contador de vistas (upsert)
	// Mantengo TU esquema (last_viewed_at).
	const qUpsertViews = `
INSERT INTO driver_views (driver_id, views_count, last_viewed_at)
VALUES ($1::uuid, 1, now())
ON CONFLICT (driver_id) DO UPDATE SET
  views_count = driver_views.views_count + 1,
  last_viewed_at = now();
`
	if _, err := tx.ExecContext(ctx, qUpsertViews, driverID); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	// 3) Leer contador actualizado
	const qGetViews = `SELECT views_count FROM driver_views WHERE driver_id = $1::uuid;`
	var viewsCount int64
	if err := tx.QueryRowContext(ctx, qGetViews, driverID).Scan(&viewsCount); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	// 4) Mask (opcional): permite ocultar campos públicos
	mask := map[string]any{}
	if len(maskBytes) > 0 {
		_ = json.Unmarshal(maskBytes, &mask)
	}

	allow := func(key string, def bool) bool {
		v, ok := mask[key]
		if !ok {
			return def
		}
		b, ok := v.(bool)
		if !ok {
			return def
		}
		return b
	}

	profile := map[string]any{
		"availability_status": availability,
		"views_count":         viewsCount,
	}

	// defaults: mostramos no-PII, pero driver puede ocultar con mask
	if allow("show_first_name", true) {
		profile["first_name"] = firstName
	}
	if allow("show_age_years", true) {
		profile["age_years"] = ageYears
	}
	if allow("show_sex", true) {
		profile["sex"] = sex
	}
	if allow("show_nationality", true) {
		profile["nationality"] = nationality
	}
	if allow("show_stars_score", true) {
		profile["stars_score"] = starsScore
	}
	if allow("show_license_category", true) {
		profile["license_category"] = licenseCategory
	}
	if allow("show_experience_years", true) {
		profile["experience_years"] = experienceYears
	}
	if allow("show_studies_text", true) {
		profile["studies_text"] = studiesText
	}
	if allow("show_background_notes", true) {
		profile["background_notes"] = backgroundNotes
	}

	// Respuesta pública (sin PII y sin ids internos)
	writeJSON(w, http.StatusOK, map[string]any{
		"public_slug": slug,
		"profile":     profile,
	})
}
