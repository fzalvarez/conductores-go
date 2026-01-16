package http

import (
	"context"
	"database/sql"
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type RatingHandler struct {
	Store *postgres.Store
}

func RegisterRatingRoutes(r chi.Router, h *RatingHandler) {
	r.Put("/companies/me/candidates/{driverId}/rating", h.UpsertDriverRating)
}

type UpsertDriverRatingRequest struct {
	Stars int `json:"stars"` // 1..5
}

func (h *RatingHandler) UpsertDriverRating(w http.ResponseWriter, r *http.Request) {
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

	var req UpsertDriverRatingRequest
	if err := readJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Stars < 1 || req.Stars > 5 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	companyID, err := h.getCompanyIDByIAM(r.Context(), p.IAMUserID)
	if err != nil || companyID == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// Solo se puede calificar si está en pipeline (no rejected)
	const qCheck = `
SELECT 1
FROM company_candidates
WHERE company_id = $1::uuid
  AND driver_id = $2::uuid
  AND status IN ('favorite','selected','hired')
LIMIT 1;
`
	var dummy int
	if err := h.Store.DB.QueryRowContext(r.Context(), qCheck, companyID, driverID).Scan(&dummy); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	tx, err := h.Store.DB.BeginTx(r.Context(), &sql.TxOptions{})
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()

	const qUpsert = `
INSERT INTO company_driver_ratings (company_id, driver_id, stars)
VALUES ($1::uuid, $2::uuid, $3)
ON CONFLICT (company_id, driver_id) DO UPDATE SET
  stars = EXCLUDED.stars,
  updated_at = now();
`
	if _, err := tx.ExecContext(r.Context(), qUpsert, companyID, driverID, req.Stars); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	const qAvg = `
SELECT COALESCE(ROUND(AVG(stars)::numeric, 1), 0.0) AS avg_score
FROM company_driver_ratings
WHERE driver_id = $1::uuid;
`
	var avgScore float64
	if err := tx.QueryRowContext(r.Context(), qAvg, driverID).Scan(&avgScore); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	const qUpdDriver = `
UPDATE drivers
SET stars_score = $2, updated_at = now()
WHERE id = $1::uuid;
`
	if _, err := tx.ExecContext(r.Context(), qUpdDriver, driverID, avgScore); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	// best-effort sync search index
	_, _ = tx.ExecContext(r.Context(), `
UPDATE driver_search_index
SET stars_score = $2, updated_at = now()
WHERE driver_id = $1::uuid;
`, driverID, avgScore)

	if err := tx.Commit(); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"company_id": companyID,
		"driver_id":  driverID,
		"stars":      req.Stars,
		"avg_score":  avgScore,
	})
}

func (h *RatingHandler) getCompanyIDByIAM(ctx context.Context, iamUserID string) (string, error) {
	const q = `SELECT company_id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyID string
	err := h.Store.DB.QueryRowContext(ctx, q, iamUserID).Scan(&companyID)
	return companyID, err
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
