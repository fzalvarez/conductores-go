package http

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/ports/auth"

	"github.com/go-chi/chi/v5"
	"github.com/jung-kurt/gofpdf"
)

type ExportHandler struct {
	Store *postgres.Store
}

func RegisterExportRoutes(r chi.Router, h *ExportHandler) {
	r.Get("/me/driver/export", h.ExportMyCV)
	r.Post("/me/driver/export-link", h.CreateMyExportLink)

	r.Get("/public/export/{token}", h.DownloadByToken)
}

func (h *ExportHandler) ExportMyCV(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		format = "pdf"
	}

	cv, err := h.loadMyCV(r, p.IAMUserID)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	filenameBase := safeFilename(fmt.Sprintf("cv-%s-%s", cv.FirstName, cv.LastName))
	if filenameBase == "" {
		filenameBase = "cv"
	}

	if format == "pdf" {
		b, err := buildPDF(cv)
		if err != nil {
			http.Error(w, "export error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, filenameBase))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}

	b := buildRTF(cv)
	w.Header().Set("Content-Type", "application/rtf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.rtf"`, filenameBase))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (h *ExportHandler) CreateMyExportLink(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok || p.IAMUserID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !hasAnyRole(p.Roles, "driver") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		format = "pdf"
	}

	ttl := qInt(r, "ttl_minutes", 24*60)
	if ttl < 5 {
		ttl = 5
	}
	if ttl > 30*24*60 {
		ttl = 30 * 24 * 60
	}

	const qDriver = `SELECT id::text FROM drivers WHERE iam_user_id = $1 LIMIT 1;`
	var driverID string
	if err := h.Store.DB.QueryRowContext(r.Context(), qDriver, p.IAMUserID).Scan(&driverID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	plainToken, err := genTokenHex(24)
	if err != nil {
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}
	tokenHash := hashToken(plainToken)
	expiresAt := time.Now().UTC().Add(time.Duration(ttl) * time.Minute)

	const qInsert = `
INSERT INTO driver_export_links (driver_id, token_hash, format, expires_at)
VALUES ($1::uuid, $2, $3, $4)
RETURNING expires_at;
`
	var savedExpires time.Time
	if err := h.Store.DB.QueryRowContext(r.Context(), qInsert, driverID, tokenHash, format, expiresAt).Scan(&savedExpires); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"format":     format,
		"token":      plainToken,
		"expires_at": savedExpires.Format(time.RFC3339),
		"public_url": "/api/v1/public/export/" + plainToken + "?format=" + format,
	})
}

func (h *ExportHandler) DownloadByToken(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(chi.URLParam(r, "token"))
	if token == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		format = "pdf"
	}

	tokenHash := hashToken(token)

	const q = `
SELECT l.driver_id::text
FROM driver_export_links l
WHERE l.token_hash = $1
  AND l.format = $2
  AND l.expires_at > now()
LIMIT 1;
`
	var driverID string
	if err := h.Store.DB.QueryRowContext(r.Context(), q, tokenHash, format).Scan(&driverID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	cv, err := h.loadCVByDriverID(r, driverID)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// auditoría export_cv (best-effort) -> actor = token_hash
	ip := requestIP(r)
	ua := r.UserAgent()
	_, _ = h.Store.DB.ExecContext(
		r.Context(),
		`INSERT INTO pii_access_logs (company_user_id, driver_id, action, ip, user_agent, token_hash)
		 VALUES (NULL, $1::uuid, 'export_cv', NULLIF($2,'' )::inet, NULLIF($3,''), $4);`,
		driverID, ip, ua, tokenHash,
	)

	// best-effort: last_used_at
	_, _ = h.Store.DB.ExecContext(r.Context(), `UPDATE driver_export_links SET last_used_at = now() WHERE token_hash = $1;`, tokenHash)

	filenameBase := safeFilename(fmt.Sprintf("cv-%s-%s", cv.FirstName, cv.LastName))
	if filenameBase == "" {
		filenameBase = "cv"
	}

	if format == "pdf" {
		b, err := buildPDF(cv)
		if err != nil {
			http.Error(w, "export error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, filenameBase))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}

	b := buildRTF(cv)
	w.Header().Set("Content-Type", "application/rtf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.rtf"`, filenameBase))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func normalizeExportFormat(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "pdf":
		return "pdf"
	case "word", "doc", "docx", "rtf":
		return "word"
	default:
		if s == "" {
			return ""
		}
		return ""
	}
}

func genTokenHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type cvData struct {
	FirstName string
	LastName  string

	Email          string
	Phone          string
	DocumentType   string
	DocumentNumber string

	AgeYears           int
	Sex                *string
	Nationality        *string
	AvailabilityStatus string
	StarsScore         float64

	LicenseNumber   *string
	LicenseCategory *string
	ExperienceYears int
	BackgroundNotes *string
	StudiesText     *string
}

func (h *ExportHandler) loadMyCV(r *http.Request, iamUserID string) (cvData, error) {
	const q = `
SELECT
  d.first_name,
  COALESCE(pii.last_name,'') AS last_name,
  COALESCE(pii.email,'') AS email,
  COALESCE(pii.phone,'') AS phone,
  COALESCE(pii.document_type,'') AS document_type,
  COALESCE(pii.document_number,'') AS document_number,

  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  p.license_number,
  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,
  p.background_notes,
  p.studies_text
FROM drivers d
LEFT JOIN driver_pii pii ON pii.driver_id = d.id
LEFT JOIN driver_profile p ON p.driver_id = d.id
WHERE d.iam_user_id = $1
LIMIT 1;
`
	var out cvData
	err := h.Store.DB.QueryRowContext(r.Context(), q, iamUserID).Scan(
		&out.FirstName,
		&out.LastName,
		&out.Email,
		&out.Phone,
		&out.DocumentType,
		&out.DocumentNumber,

		&out.AgeYears,
		&out.Sex,
		&out.Nationality,
		&out.AvailabilityStatus,
		&out.StarsScore,

		&out.LicenseNumber,
		&out.LicenseCategory,
		&out.ExperienceYears,
		&out.BackgroundNotes,
		&out.StudiesText,
	)
	return out, err
}

func (h *ExportHandler) loadCVByDriverID(r *http.Request, driverID string) (cvData, error) {
	const q = `
SELECT
  d.first_name,
  COALESCE(pii.last_name,'') AS last_name,
  COALESCE(pii.email,'') AS email,
  COALESCE(pii.phone,'') AS phone,
  COALESCE(pii.document_type,'') AS document_type,
  COALESCE(pii.document_number,'') AS document_number,

  d.age_years,
  d.sex,
  d.nationality,
  d.availability_status,
  d.stars_score,

  p.license_number,
  p.license_category,
  COALESCE(p.experience_years, 0) AS experience_years,
  p.background_notes,
  p.studies_text
FROM drivers d
LEFT JOIN driver_pii pii ON pii.driver_id = d.id
LEFT JOIN driver_profile p ON p.driver_id = d.id
WHERE d.id = $1::uuid
LIMIT 1;
`
	var out cvData
	err := h.Store.DB.QueryRowContext(r.Context(), q, driverID).Scan(
		&out.FirstName,
		&out.LastName,
		&out.Email,
		&out.Phone,
		&out.DocumentType,
		&out.DocumentNumber,

		&out.AgeYears,
		&out.Sex,
		&out.Nationality,
		&out.AvailabilityStatus,
		&out.StarsScore,

		&out.LicenseNumber,
		&out.LicenseCategory,
		&out.ExperienceYears,
		&out.BackgroundNotes,
		&out.StudiesText,
	)
	return out, err
}

func buildPDF(cv cvData) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 18)
	pdf.Cell(0, 10, fmt.Sprintf("%s %s", cv.FirstName, cv.LastName))
	pdf.Ln(12)

	pdf.SetFont("Arial", "", 11)

	lines := []string{
		fmt.Sprintf("Email: %s", cv.Email),
		fmt.Sprintf("Teléfono: %s", cv.Phone),
		fmt.Sprintf("Documento: %s %s", cv.DocumentType, cv.DocumentNumber),
		"",
		fmt.Sprintf("Edad: %d", cv.AgeYears),
		fmt.Sprintf("Disponibilidad: %s", cv.AvailabilityStatus),
		fmt.Sprintf("Puntaje: %.1f", cv.StarsScore),
	}
	if cv.Sex != nil && *cv.Sex != "" {
		lines = append(lines, fmt.Sprintf("Sexo: %s", *cv.Sex))
	}
	if cv.Nationality != nil && *cv.Nationality != "" {
		lines = append(lines, fmt.Sprintf("Nacionalidad: %s", *cv.Nationality))
	}

	lines = append(lines, "", "Perfil profesional:")

	if cv.LicenseNumber != nil && *cv.LicenseNumber != "" {
		lines = append(lines, fmt.Sprintf("Licencia: %s", *cv.LicenseNumber))
	}
	if cv.LicenseCategory != nil && *cv.LicenseCategory != "" {
		lines = append(lines, fmt.Sprintf("Categoría: %s", *cv.LicenseCategory))
	}
	lines = append(lines, fmt.Sprintf("Años de experiencia: %d", cv.ExperienceYears))

	if cv.StudiesText != nil && strings.TrimSpace(*cv.StudiesText) != "" {
		lines = append(lines, "", "Estudios:")
		lines = append(lines, wrapForPDF(*cv.StudiesText, 90)...)
	}

	if cv.BackgroundNotes != nil && strings.TrimSpace(*cv.BackgroundNotes) != "" {
		lines = append(lines, "", "Antecedentes / Notas:")
		lines = append(lines, wrapForPDF(*cv.BackgroundNotes, 90)...)
	}

	for _, ln := range lines {
		pdf.MultiCell(0, 6, ln, "", "", false)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func wrapForPDF(s string, max int) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	parts := strings.Split(s, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			out = append(out, "")
			continue
		}
		for len(p) > max {
			out = append(out, p[:max])
			p = strings.TrimSpace(p[max:])
		}
		out = append(out, p)
	}
	return out
}

func buildRTF(cv cvData) []byte {
	var b strings.Builder
	b.WriteString("{\\rtf1\\ansi\\deff0\n")

	b.WriteString("\\fs36\\b ")
	b.WriteString(rtfEsc(fmt.Sprintf("%s %s", cv.FirstName, cv.LastName)))
	b.WriteString("\\b0\\fs22\\par\n\\par\n")

	writeRTFLine(&b, fmt.Sprintf("Email: %s", cv.Email))
	writeRTFLine(&b, fmt.Sprintf("Teléfono: %s", cv.Phone))
	writeRTFLine(&b, fmt.Sprintf("Documento: %s %s", cv.DocumentType, cv.DocumentNumber))
	b.WriteString("\\par\n")

	writeRTFLine(&b, fmt.Sprintf("Edad: %d", cv.AgeYears))
	if cv.Sex != nil && *cv.Sex != "" {
		writeRTFLine(&b, fmt.Sprintf("Sexo: %s", *cv.Sex))
	}
	if cv.Nationality != nil && *cv.Nationality != "" {
		writeRTFLine(&b, fmt.Sprintf("Nacionalidad: %s", *cv.Nationality))
	}
	writeRTFLine(&b, fmt.Sprintf("Disponibilidad: %s", cv.AvailabilityStatus))
	writeRTFLine(&b, fmt.Sprintf("Puntaje: %.1f", cv.StarsScore))
	b.WriteString("\\par\n")

	b.WriteString("\\b ")
	b.WriteString(rtfEsc("Perfil profesional:"))
	b.WriteString("\\b0\\par\n")

	if cv.LicenseNumber != nil && *cv.LicenseNumber != "" {
		writeRTFLine(&b, fmt.Sprintf("Licencia: %s", *cv.LicenseNumber))
	}
	if cv.LicenseCategory != nil && *cv.LicenseCategory != "" {
		writeRTFLine(&b, fmt.Sprintf("Categoría: %s", *cv.LicenseCategory))
	}
	writeRTFLine(&b, fmt.Sprintf("Años de experiencia: %d", cv.ExperienceYears))

	if cv.StudiesText != nil && strings.TrimSpace(*cv.StudiesText) != "" {
		b.WriteString("\\par\n\\b ")
		b.WriteString(rtfEsc("Estudios:"))
		b.WriteString("\\b0\\par\n")
		writeRTFParagraph(&b, *cv.StudiesText)
	}

	if cv.BackgroundNotes != nil && strings.TrimSpace(*cv.BackgroundNotes) != "" {
		b.WriteString("\\par\n\\b ")
		b.WriteString(rtfEsc("Antecedentes / Notas:"))
		b.WriteString("\\b0\\par\n")
		writeRTFParagraph(&b, *cv.BackgroundNotes)
	}

	b.WriteString("}")
	return []byte(b.String())
}

func writeRTFLine(b *strings.Builder, s string) {
	b.WriteString(rtfEsc(s))
	b.WriteString("\\par\n")
}

func writeRTFParagraph(b *strings.Builder, s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			b.WriteString("\\par\n")
			continue
		}
		b.WriteString(rtfEsc(ln))
		b.WriteString("\\par\n")
	}
}

func rtfEsc(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `{`, `\{`)
	s = strings.ReplaceAll(s, `}`, `\}`)
	return s
}

var reFile = regexp.MustCompile(`[^a-zA-Z0-9\-_]+`)

func safeFilename(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = reFile.ReplaceAllString(s, "")
	s = strings.Trim(s, "-_")
	if len(s) > 64 {
		s = s[:64]
	}
	return strings.ToLower(s)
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
