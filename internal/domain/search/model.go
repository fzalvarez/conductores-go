package search

// DriverCard: resultado de búsqueda SIN PII.
type DriverCard struct {
	DriverID string

	FirstName string
	Age       int
	Sex       string

	LicenseCategory string
	ExperienceYears int
	Availability    string
	StarsScore      float64
}
