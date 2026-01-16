// internal/ports/http/handler_privacy.go
package http

import (
	"net/http"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
)

type PrivacyHandler struct {
	Store *postgres.Store
}

func RegisterPrivacyRoutes(r chi.Router, h *PrivacyHandler) {
	r.Get("/drivers/{driverId}/contact", h.GetDriverContact)
}

func (h *PrivacyHandler) GetDriverContact(w http.ResponseWriter, r *http.Request) {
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

	// Resolve company_user_id by iam_user_id
	const qUser = `SELECT id::text FROM company_users WHERE iam_user_id = $1;`
	var companyUserID string
	if err := h.Store.DB.QueryRowContext(r.Context(), qUser, p.IAMUserID).Scan(&companyUserID); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// Fetch PII (minimal)
	const qPII = `
SELECT email, phone, last_name
FROM driver_pii
WHERE driver_id = $1::uuid;
`
	var email, phone, lastName string
	if err := h.Store.DB.QueryRowContext(r.Context(), qPII, driverID).Scan(&email, &phone, &lastName); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// Audit log
	const qLog = `
INSERT INTO pii_access_logs (company_user_id, driver_id, action, ip, user_agent)
VALUES ($1::uuid, $2::uuid, 'view_contact', $3, $4);
`
	ip := r.Header.Get("X-Forwarded-For")
	ua := r.UserAgent()
	_, _ = h.Store.DB.ExecContext(r.Context(), qLog, companyUserID, driverID, nullable(ip), nullable(ua))

	writeJSON(w, http.StatusOK, map[string]any{
		"driver_id": driverID,
		"last_name": lastName,
		"email":     email,
		"phone":     phone,
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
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
