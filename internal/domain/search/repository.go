package search

type Repository interface {
	Search(filters map[string]any) ([]DriverCard, error)
}
