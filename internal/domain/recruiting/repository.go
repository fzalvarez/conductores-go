package recruiting

type Repository interface {
	UpsertCandidate(c *CompanyCandidate) error
}
