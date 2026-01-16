package http

import (
	"fmt"
	"net/http"

	"conductores/internal/adapters/storage/postgres"

	"github.com/go-chi/chi/v5"
)

type PublicSearchHandler struct {
	Store *postgres.Store
}

func RegisterPublicSearchRoutes(r chi.Router, h *PublicSearchHandler) {
	r.Get("/public/search", h.SearchSimulated)
}

func (h *PublicSearchHandler) SearchSimulated(w http.ResponseWriter, r *http.Request) {
	filters, err := ParseSearchFilters(r)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	limit := qInt(r, "limit", 20)
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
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

	limitPH := len(args) + 1
	offsetPH := len(args) + 2

	qList := fmt.Sprintf(`
SELECT
  s.age_years,
  s.sex,
  s.availability_status,
  s.stars_score,
  s.license_category,
  s.experience_years
FROM driver_search_index s
%s
ORDER BY s.stars_score DESC, s.updated_at DESC
LIMIT $%d OFFSET $%d;
`, where, limitPH, offsetPH)

	listArgs := append(append([]any{}, args...), limit, offset)

	rows, err := h.Store.DB.QueryContext(r.Context(), qList, listArgs...)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Item struct {
		AgeYears        int     `json:"age_years"`
		Sex             *string `json:"sex,omitempty"`
		Availability    string  `json:"availability_status"`
		StarsScore      float64 `json:"stars_score"`
		LicenseCategory *string `json:"license_category,omitempty"`
		ExperienceYears int     `json:"experience_years"`
	}

	items := make([]Item, 0, limit)
	for rows.Next() {
		var it Item
		if err := rows.Scan(
			&it.AgeYears,
			&it.Sex,
			&it.Availability,
			&it.StarsScore,
			&it.LicenseCategory,
			&it.ExperienceYears,
		); err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mode":   "public_simulated",
		"total":  total,
		"limit":  limit,
		"offset": offset,
		"items":  items,
	})
}
