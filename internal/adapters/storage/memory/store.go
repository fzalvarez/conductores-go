package memory

// Store in-memory (útil para tests rápidos o modo demo).
type Store struct{}

func New() *Store { return &Store{} }
