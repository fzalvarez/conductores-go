package privacy

type Repository interface {
	GetDriverPII(driverID string) (*DriverPII, error)
	LogPIIAccess(entry *PIIAccessLog) error
}
