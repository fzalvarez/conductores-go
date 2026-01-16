package privacy

type DriverPII struct {
	DriverID       string
	Email          string
	Phone          string
	DocumentType   string
	DocumentNumber string
	LastName       string
}

type PIIAccessLog struct {
	CompanyUserID string
	DriverID      string
	Action        string
}
