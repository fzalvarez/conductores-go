package http

import (
	"fmt"
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type SearchHandler struct {
	Store *postgres.Store
}

func RegisterSearchRoutes(r chi.Router, h *SearchHandler) {
	r.Get("/search", h.SearchForCompany)
}

func (h *SearchHandler) SearchForCompany(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "company_admin", "company_recruiter") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const qCompany = `SELECT company_id::text FROM company_users WHERE iam_user_id = $1 LIMIT 1;`
	var companyID string
	if err := h.Store.DB.QueryRowContext(r.Context(), qCompany, p.IAMUserID).Scan(&companyID); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	filters, err := ParseSearchFilters(r)
	if err != nil {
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

	where, args := filters.SQLWhereForIndex()

	// total
	qCount := `
SELECT COUNT(*)
FROM driver_search_index s
` + where + `;`

	var total int64
	if err := h.Store.DB.QueryRowContext(r.Context(), qCount, args...).Scan(&total); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	// placeholders dinámicos
	companyPH := len(args) + 1
	limitPH := len(args) + 2
	offsetPH := len(args) + 3

	qList := fmt.Sprintf(`
SELECT
  s.driver_id::text,
  d.first_name,
  d.nationality,

  s.age_years,
  s.sex,
  s.availability_status,
  s.stars_score,
  s.license_category,
  s.experience_years,

  COALESCE(v.views_count, 0) AS views_count,
  cc.status
FROM driver_search_index s
JOIN drivers d ON d.id = s.driver_id
LEFT JOIN driver_views v ON v.driver_id = s.driver_id
LEFT JOIN company_candidates cc
  ON cc.company_id = $%d::uuid AND cc.driver_id = s.driver_id
%s
ORDER BY s.stars_score DESC, s.updated_at DESC
LIMIT $%d OFFSET $%d;
`, companyPH, where, limitPH, offsetPH)

	listArgs := append(append([]any{}, args...), companyID, limit, offset)

	rows, err := h.Store.DB.QueryContext(r.Context(), qList, listArgs...)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Item struct {
		DriverID string `json:"driver_id"`

		FirstName   string  `json:"first_name"`
		Nationality *string `json:"nationality,omitempty"`

		AgeYears     int     `json:"age_years"`
		Sex          *string `json:"sex,omitempty"`
		Availability string  `json:"availability_status"`
		StarsScore   float64 `json:"stars_score"`

		LicenseCategory *string `json:"license_category,omitempty"`
		ExperienceYears int     `json:"experience_years"`
		ViewsCount      int64   `json:"views_count"`

		CandidateStatus *string `json:"candidate_status,omitempty"`
	}

	items := make([]Item, 0, limit)
	for rows.Next() {
		var it Item
		if err := rows.Scan(
			&it.DriverID,
			&it.FirstName,
			&it.Nationality,
			&it.AgeYears,
			&it.Sex,
			&it.Availability,
			&it.StarsScore,
			&it.LicenseCategory,
			&it.ExperienceYears,
			&it.ViewsCount,
			&it.CandidateStatus,
		); err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total":  total,
		"limit":  limit,
		"offset": offset,
		"items":  items,
	})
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
