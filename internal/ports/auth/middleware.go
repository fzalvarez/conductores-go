package auth

import "net/http"

// Middleware de auth (placeholder) que debería validar JWT con odin-iam.
type Middleware interface {
	Wrap(next http.Handler) http.Handler
}
