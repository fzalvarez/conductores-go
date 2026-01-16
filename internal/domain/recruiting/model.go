package recruiting

type CandidateStatus string

const (
	StatusFavorite CandidateStatus = "favorite"
	StatusSelected CandidateStatus = "selected"
	StatusHired    CandidateStatus = "hired"
	StatusRejected CandidateStatus = "rejected"
)

type CompanyCandidate struct {
	CompanyID string
	DriverID  string
	Status    CandidateStatus
	Notes     *string
}
