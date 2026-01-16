package companies

type Company struct {
	ID   string
	Name string
	RUC  *string
}

type CompanyUserRole string

const (
	RoleAdmin     CompanyUserRole = "admin"
	RoleRecruiter CompanyUserRole = "recruiter"
)

type CompanyUser struct {
	ID        string
	CompanyID string
	IAMUserID string
	Role      CompanyUserRole
}
