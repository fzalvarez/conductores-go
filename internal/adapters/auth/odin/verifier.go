package odin

// Verifier: placeholder del verificador JWT.
// Etapa 1: dejamos el contrato + lugar para integrar JWKS/issuer/audience.
type Verifier struct {
	Issuer   string
	Audience string
	JWKSURL  string
}

func NewVerifier(issuer, audience, jwksURL string) *Verifier {
	return &Verifier{
		Issuer:   issuer,
		Audience: audience,
		JWKSURL:  jwksURL,
	}
}

// VerifyToken debería devolver claims mínimos (sub, roles/scopes).
func (v *Verifier) VerifyToken(raw string) (map[string]any, error) {
	// TODO: integrar odin-iam (JWKS + validación)
	return map[string]any{}, nil
}
