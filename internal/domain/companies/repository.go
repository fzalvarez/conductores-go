package companies

type Repository interface {
	GetCompanyUserByIAM(iamUserID string) (*CompanyUser, error)
	UpsertCompany(c *Company) error
	UpsertCompanyUser(u *CompanyUser) error
}
