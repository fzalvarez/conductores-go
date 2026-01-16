package http

import (
	"database/sql"
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type CompanyHandler struct {
	Store *postgres.Store
}

type UpsertCompanyMeRequest struct {
	Name string  `json:"name"`
	RUC  *string `json:"ruc,omitempty"`
	Role *string `json:"role,omitempty"` // admin|recruiter (optional)
}

func RegisterCompanyRoutes(r chi.Router, h *CompanyHandler) {
	r.Post("/companies/me", h.UpsertCompanyMe)

	// NUEVO: listar pipeline/candidatos (empresa) sin PII
	r.Get("/companies/me/candidates", h.ListMyCandidates)
}

func (h *CompanyHandler) UpsertCompanyMe(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "company_admin", "company_recruiter") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req UpsertCompanyMeRequest
	if err := readJSON(r, &req); err != nil || req.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	role := "recruiter"
	if hasAnyRole(p.Roles, "company_admin") {
		role = "admin"
	}
	if req.Role != nil && (*req.Role == "admin" || *req.Role == "recruiter") {
		// allow body override only if token includes admin
		if *req.Role == "admin" && !hasAnyRole(p.Roles, "company_admin") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		role = *req.Role
	}

	tx, err := h.Store.DB.BeginTx(r.Context(), &sql.TxOptions{})
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()

	const qCompany = `
INSERT INTO companies (name, ruc)
VALUES ($1, $2)
ON CONFLICT (ruc) DO UPDATE SET
  name = EXCLUDED.name,
  updated_at = now()
RETURNING id::text;
`
	var companyID string
	var ruc any = nil
	if req.RUC != nil && *req.RUC != "" {
		ruc = *req.RUC
	}
	if err := tx.QueryRowContext(r.Context(), qCompany, req.Name, ruc).Scan(&companyID); err != nil {
		// If ruc is null, conflict won't work; fallback: create new company
		const qNoRuc = `INSERT INTO companies (name) VALUES ($1) RETURNING id::text;`
		if ruc == nil {
			if err2 := tx.QueryRowContext(r.Context(), qNoRuc, req.Name).Scan(&companyID); err2 != nil {
				http.Error(w, "db error", http.StatusInternalServerError)
				return
			}
		} else {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}
	}

	const qUser = `
INSERT INTO company_users (company_id, iam_user_id, role)
VALUES ($1::uuid, $2, $3)
ON CONFLICT (iam_user_id) DO UPDATE SET
  company_id = EXCLUDED.company_id,
  role = EXCLUDED.role,
  updated_at = now()
RETURNING id::text;
`
	var companyUserID string
	if err := tx.QueryRowContext(r.Context(), qUser, companyID, p.IAMUserID, role).Scan(&companyUserID); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"company_id":      companyID,
		"company_user_id": companyUserID,
		"role":            role,
	})
}

// =========================
// GET /api/v1/companies/me/candidates?status=favorite
// Devuelve listado SIN PII
// =========================
func (h *CompanyHandler) ListMyCandidates(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "company_admin", "company_recruiter") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	status := r.URL.Query().Get("status")
	if status != "" && status != "favorite" && status != "selected" && status != "hired" && status != "rejected" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	limit := qInt(r, "limit", 20)
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	offset := qInt(r, "offset", 0)
	if offset < 0 {
		offset = 0
	}

	// company_id desde company_users
	const qCompany = `SELECT company_id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyID string
	if err := h.Store.DB.QueryRowContext(r.Context(), qCompany, p.IAMUserID).Scan(&companyID); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const q = `
SELECT
  cc.driver_id::text,
  cc.status,
  cc.notes,
  cc.updated_at,

  d.first_name,
  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,

  COALESCE(v.views_count, 0) AS views_count
FROM company_candidates cc
JOIN drivers d ON d.id = cc.driver_id
LEFT JOIN driver_profile p ON p.driver_id = d.id
LEFT JOIN driver_views v ON v.driver_id = d.id
WHERE cc.company_id = $1::uuid
  AND ($2::text IS NULL OR cc.status = $2)
ORDER BY cc.updated_at DESC
LIMIT $3 OFFSET $4;
`

	var statusArg any = nil
	if status != "" {
		statusArg = status
	}

	rows, err := h.Store.DB.QueryContext(r.Context(), q, companyID, statusArg, limit, offset)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type CandidateItem struct {
		DriverID  string  `json:"driver_id"`
		Status    string  `json:"status"`
		Notes     *string `json:"notes,omitempty"`
		UpdatedAt any     `json:"updated_at"`

		Driver struct {
			FirstName       string  `json:"first_name"`
			AgeYears        int     `json:"age_years"`
			Sex             *string `json:"sex,omitempty"`
			Nationality     *string `json:"nationality,omitempty"`
			Availability    string  `json:"availability_status"`
			StarsScore      float64 `json:"stars_score"`
			LicenseCategory *string `json:"license_category,omitempty"`
			ExperienceYears int     `json:"experience_years"`
			ViewsCount      int64   `json:"views_count"`
		} `json:"driver"`
	}

	items := make([]CandidateItem, 0, limit)
	for rows.Next() {
		var it CandidateItem

		var sex *string
		var nat *string
		var licenseCat *string

		if err := rows.Scan(
			&it.DriverID,
			&it.Status,
			&it.Notes,
			&it.UpdatedAt,
			&it.Driver.FirstName,
			&it.Driver.AgeYears,
			&sex,
			&nat,
			&it.Driver.Availability,
			&it.Driver.StarsScore,
			&licenseCat,
			&it.Driver.ExperienceYears,
			&it.Driver.ViewsCount,
		); err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		it.Driver.Sex = sex
		it.Driver.Nationality = nat
		it.Driver.LicenseCategory = licenseCat

		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
		"status": func() any {
			if status == "" {
				return nil
			}
			return status
		}(),
	})
}
