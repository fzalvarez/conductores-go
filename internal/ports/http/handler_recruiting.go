package http

import (
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type RecruitingHandler struct {
	Store *postgres.Store
}

type UpsertCandidateRequest struct {
	Status string  `json:"status"` // favorite|selected|hired|rejected
	Notes  *string `json:"notes,omitempty"`
}

type PatchCandidateRequest struct {
	Status *string `json:"status,omitempty"` // favorite|selected|hired|rejected
	Notes  *string `json:"notes,omitempty"`
}

func RegisterRecruitingRoutes(r chi.Router, h *RecruitingHandler) {
	r.Put("/companies/me/candidates/{driverId}", h.UpsertCandidate)
	r.Get("/companies/me/candidates/{driverId}", h.GetCandidate)
	r.Patch("/companies/me/candidates/{driverId}", h.PatchCandidate)

	// PII reveal (audit)
	r.Get("/companies/me/candidates/{driverId}/contact", h.GetCandidateContact)
}

func (h *RecruitingHandler) UpsertCandidate(w http.ResponseWriter, r *http.Request) {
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

	var req UpsertCandidateRequest
	if err := readJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !isValidCandidateStatus(req.Status) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	companyID, err := h.getCompanyIDByIAM(r, p.IAMUserID)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var notes any = nil
	if req.Notes != nil && *req.Notes != "" {
		notes = *req.Notes
	}

	const q = `
INSERT INTO company_candidates (company_id, driver_id, status, notes)
VALUES ($1::uuid, $2::uuid, $3, $4)
ON CONFLICT (company_id, driver_id) DO UPDATE SET
  status = EXCLUDED.status,
  notes = EXCLUDED.notes,
  updated_at = now();
`
	if _, err := h.Store.DB.ExecContext(r.Context(), q, companyID, driverID, req.Status, notes); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"company_id": companyID,
		"driver_id":  driverID,
		"status":     req.Status,
	})
}

func (h *RecruitingHandler) PatchCandidate(w http.ResponseWriter, r *http.Request) {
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

	var req PatchCandidateRequest
	if err := readJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Status == nil && req.Notes == nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Status != nil && !isValidCandidateStatus(*req.Status) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	companyID, err := h.getCompanyIDByIAM(r, p.IAMUserID)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if req.Status == nil {
		const qUpd = `
UPDATE company_candidates
SET notes = $3, updated_at = now()
WHERE company_id = $1::uuid AND driver_id = $2::uuid;
`
		var notes any = nil
		if req.Notes != nil && *req.Notes != "" {
			notes = *req.Notes
		}
		res, err := h.Store.DB.ExecContext(r.Context(), qUpd, companyID, driverID, notes)
		if err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"company_id": companyID,
			"driver_id":  driverID,
		})
		return
	}

	var notes any = nil
	if req.Notes != nil && *req.Notes != "" {
		notes = *req.Notes
	}

	const q = `
INSERT INTO company_candidates (company_id, driver_id, status, notes)
VALUES ($1::uuid, $2::uuid, $3, $4)
ON CONFLICT (company_id, driver_id) DO UPDATE SET
  status = EXCLUDED.status,
  notes = EXCLUDED.notes,
  updated_at = now();
`
	if _, err := h.Store.DB.ExecContext(r.Context(), q, companyID, driverID, *req.Status, notes); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"company_id": companyID,
		"driver_id":  driverID,
		"status":     *req.Status,
	})
}

func (h *RecruitingHandler) GetCandidate(w http.ResponseWriter, r *http.Request) {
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

	companyID, err := h.getCompanyIDByIAM(r, p.IAMUserID)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const q = `
SELECT
  cc.driver_id::text,
  cc.status,
  cc.notes,
  cc.updated_at::text,

  d.first_name,
  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,

  pub.public_slug,
  pub.is_public,

  COALESCE(v.views_count, 0) AS views_count
FROM company_candidates cc
JOIN drivers d ON d.id = cc.driver_id
LEFT JOIN driver_profile p ON p.driver_id = d.id
LEFT JOIN driver_public_profile pub ON pub.driver_id = d.id
LEFT JOIN driver_views v ON v.driver_id = d.id
WHERE cc.company_id = $1::uuid
  AND cc.driver_id = $2::uuid
LIMIT 1;
`

	var (
		outDriverID string
		status      string
		notes       *string
		updatedAt   string

		firstName    string
		ageYears     int
		sex          *string
		nationality  *string
		availability string
		starsScore   float64

		licenseCat *string
		experience int

		publicSlug *string
		isPublic   *bool

		viewsCount int64
	)

	if err := h.Store.DB.QueryRowContext(r.Context(), q, companyID, driverID).Scan(
		&outDriverID,
		&status,
		&notes,
		&updatedAt,

		&firstName,
		&ageYears,
		&sex,
		&nationality,
		&availability,
		&starsScore,

		&licenseCat,
		&experience,

		&publicSlug,
		&isPublic,

		&viewsCount,
	); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"candidate": map[string]any{
			"driver_id":  outDriverID,
			"status":     status,
			"notes":      notes,
			"updated_at": updatedAt,
		},
		"driver": map[string]any{
			"id":                  outDriverID,
			"first_name":          firstName,
			"age_years":           ageYears,
			"sex":                 sex,
			"nationality":         nationality,
			"availability_status": availability,
			"stars_score":         starsScore,
			"license_category":    licenseCat,
			"experience_years":    experience,
			"public_slug":         publicSlug,
			"is_public":           isPublic,
			"views_count":         viewsCount,
		},
	})
}

func (h *RecruitingHandler) GetCandidateContact(w http.ResponseWriter, r *http.Request) {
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

	companyID, err := h.getCompanyIDByIAM(r, p.IAMUserID)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// Necesitamos company_user_id para auditoría
	const qCompanyUser = `SELECT id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyUserID string
	if err := h.Store.DB.QueryRowContext(r.Context(), qCompanyUser, p.IAMUserID).Scan(&companyUserID); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const q = `
SELECT
  d.id::text,
  d.first_name,
  pii.last_name,
  pii.email,
  pii.phone,
  pii.document_type,
  pii.document_number,
  cc.status
FROM company_candidates cc
JOIN drivers d ON d.id = cc.driver_id
JOIN driver_pii pii ON pii.driver_id = d.id
WHERE cc.company_id = $1::uuid
  AND cc.driver_id = $2::uuid
  AND cc.status IN ('favorite','selected','hired')
LIMIT 1;
`

	var (
		id        string
		firstName string
		lastName  string
		email     string
		phone     string
		docType   string
		docNumber string
		status    string
	)

	if err := h.Store.DB.QueryRowContext(r.Context(), q, companyID, driverID).Scan(
		&id,
		&firstName,
		&lastName,
		&email,
		&phone,
		&docType,
		&docNumber,
		&status,
	); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// Auditoría (best-effort)
	ip := requestIP(r)
	ua := r.UserAgent()
	_, _ = h.Store.DB.ExecContext(
		r.Context(),
		`INSERT INTO pii_access_logs (company_user_id, driver_id, action, ip, user_agent)
		 VALUES ($1::uuid, $2::uuid, 'view_contact', NULLIF($3,'' )::inet, NULLIF($4,''));`,
		companyUserID, driverID, ip, ua,
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"driver_id": id,
		"status":    status,
		"contact": map[string]any{
			"first_name":      firstName,
			"last_name":       lastName,
			"email":           email,
			"phone":           phone,
			"document_type":   docType,
			"document_number": docNumber,
		},
	})
}

func (h *RecruitingHandler) getCompanyIDByIAM(r *http.Request, iamUserID string) (string, error) {
	const qCompany = `SELECT company_id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyID string
	err := h.Store.DB.QueryRowContext(r.Context(), qCompany, iamUserID).Scan(&companyID)
	return companyID, err
}

func isValidCandidateStatus(s string) bool {
	return s == "favorite" || s == "selected" || s == "hired" || s == "rejected"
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
