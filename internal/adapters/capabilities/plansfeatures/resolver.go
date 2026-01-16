package plansfeatures

// Resolver decide features/planes efectivos (si luego conectas con plans-features).
type Resolver struct {
	Client *Client
}

func NewResolver(c *Client) *Resolver { return &Resolver{Client: c} }
