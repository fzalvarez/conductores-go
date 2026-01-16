package http

import (
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type MeHandler struct {
	Store *postgres.Store
}

func RegisterMeRoutes(r chi.Router, h *MeHandler) {
	r.Get("/me/driver", h.GetMeDriver)
	r.Get("/me/public-profile", h.GetMePublicProfile)
}

// =========================
// GET /api/v1/me/driver
// (incluye PII porque es "me")
// =========================
func (h *MeHandler) GetMeDriver(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const q = `
SELECT
  d.id::text,
  d.iam_user_id,
  d.first_name,
  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  pii.last_name,
  pii.email,
  pii.phone,
  pii.document_type,
  pii.document_number,

  p.license_number,
  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,
  p.background_notes,
  p.studies_text,

  pub.public_slug,
  pub.is_public,

  COALESCE(v.views_count, 0) AS views_count
FROM drivers d
LEFT JOIN driver_pii pii ON pii.driver_id = d.id
LEFT JOIN driver_profile p ON p.driver_id = d.id
LEFT JOIN driver_public_profile pub ON pub.driver_id = d.id
LEFT JOIN driver_views v ON v.driver_id = d.id
WHERE d.iam_user_id = $1
LIMIT 1;
`

	type resp struct {
		Driver struct {
			ID                 string  `json:"id"`
			IAMUserID          string  `json:"iam_user_id"`
			FirstName          string  `json:"first_name"`
			LastName           *string `json:"last_name,omitempty"`
			AgeYears           int     `json:"age_years"`
			Sex                *string `json:"sex,omitempty"`
			Nationality        *string `json:"nationality,omitempty"`
			AvailabilityStatus string  `json:"availability_status"`
			StarsScore         float64 `json:"stars_score"`
			ViewsCount         int64   `json:"views_count"`

			Email          *string `json:"email,omitempty"`
			Phone          *string `json:"phone,omitempty"`
			DocumentType   *string `json:"document_type,omitempty"`
			DocumentNumber *string `json:"document_number,omitempty"`

			LicenseNumber   *string `json:"license_number,omitempty"`
			LicenseCategory *string `json:"license_category,omitempty"`
			ExperienceYears int     `json:"experience_years"`
			BackgroundNotes *string `json:"background_notes,omitempty"`
			StudiesText     *string `json:"studies_text,omitempty"`

			PublicSlug *string `json:"public_slug,omitempty"`
			IsPublic   *bool   `json:"is_public,omitempty"`
		} `json:"driver"`
	}

	var out resp

	var (
		lastName    *string
		email       *string
		phone       *string
		docType     *string
		docNumber   *string
		licenseNum  *string
		licenseCat  *string
		bgNotes     *string
		studies     *string
		publicSlug  *string
		isPublic    *bool
		sex         *string
		nationality *string
		viewsCount  int64
	)

	err := h.Store.DB.QueryRowContext(r.Context(), q, p.IAMUserID).Scan(
		&out.Driver.ID,
		&out.Driver.IAMUserID,
		&out.Driver.FirstName,
		&out.Driver.AgeYears,
		&sex,
		&nationality,
		&out.Driver.AvailabilityStatus,
		&out.Driver.StarsScore,

		&lastName,
		&email,
		&phone,
		&docType,
		&docNumber,

		&licenseNum,
		&licenseCat,
		&out.Driver.ExperienceYears,
		&bgNotes,
		&studies,

		&publicSlug,
		&isPublic,

		&viewsCount,
	)

	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	out.Driver.Sex = sex
	out.Driver.Nationality = nationality
	out.Driver.ViewsCount = viewsCount

	out.Driver.LastName = lastName
	out.Driver.Email = email
	out.Driver.Phone = phone
	out.Driver.DocumentType = docType
	out.Driver.DocumentNumber = docNumber

	out.Driver.LicenseNumber = licenseNum
	out.Driver.LicenseCategory = licenseCat
	out.Driver.BackgroundNotes = bgNotes
	out.Driver.StudiesText = studies

	out.Driver.PublicSlug = publicSlug
	out.Driver.IsPublic = isPublic

	writeJSON(w, http.StatusOK, out)
}

// =========================
// GET /api/v1/me/public-profile
// (solo conductor) resumen del link público + views
// =========================
func (h *MeHandler) GetMePublicProfile(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	const q = `
SELECT
  d.id::text,
  pub.public_slug,
  pub.is_public,
  pub.public_fields_mask,
  COALESCE(v.views_count, 0) AS views_count
FROM drivers d
LEFT JOIN driver_public_profile pub ON pub.driver_id = d.id
LEFT JOIN driver_views v ON v.driver_id = d.id
WHERE d.iam_user_id = $1
LIMIT 1;
`

	var (
		driverID   string
		publicSlug *string
		isPublic   *bool
		fieldsMask any
		viewsCount int64
	)

	if err := h.Store.DB.QueryRowContext(r.Context(), q, p.IAMUserID).Scan(
		&driverID,
		&publicSlug,
		&isPublic,
		&fieldsMask,
		&viewsCount,
	); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"driver_id": driverID,
		"public_profile": map[string]any{
			"public_slug":        publicSlug,
			"is_public":          isPublic,
			"public_fields_mask": fieldsMask,
			"views_count":        viewsCount,
			"public_url": func() any {
				if publicSlug == nil || *publicSlug == "" {
					return nil
				}
				return "/p/" + *publicSlug
			}(),
		},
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
