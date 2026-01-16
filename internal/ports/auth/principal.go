package auth

type Principal struct {
	IAMUserID string
	Roles     []string
	// Opcional futuro: CompanyID, TenantID, etc.
}
