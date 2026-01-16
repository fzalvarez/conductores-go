package drivers

type Repository interface {
	GetByID(id string) (*Driver, error)
	GetByIAMUserID(iamUserID string) (*Driver, error)
	Upsert(d *Driver) error
}
