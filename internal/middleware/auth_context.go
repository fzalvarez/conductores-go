package middleware

import (
	"net/http"
	"strings"

	"conductores/internal/adapters/auth/odin"
	"conductores/internal/ports/auth"
)

type AuthContext struct {
	Env      string
	Verifier *odin.Verifier
}

// Dev mode (APP_ENV=local):
// - X-Dev-User: <iam_user_id>
// - X-Dev-Roles: role1,role2
func NewAuthContext(env string, v *odin.Verifier) *AuthContext {
	return &AuthContext{Env: env, Verifier: v}
}

func (m *AuthContext) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Dev shortcut
		if strings.ToLower(m.Env) == "local" {
			devUser := strings.TrimSpace(r.Header.Get("X-Dev-User"))
			if devUser != "" {
				roles := splitCSV(r.Header.Get("X-Dev-Roles"))
				p := auth.Principal{IAMUserID: devUser, Roles: roles}
				next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
				return
			}
		}

		// Real JWT path (placeholder until odin verifier is implemented)
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(strings.ToLower(h), "bearer ") {
			next.ServeHTTP(w, r) // anonymous allowed; handlers enforce where needed
			return
		}

		raw := strings.TrimSpace(h[len("Bearer "):])
		claims, err := m.Verifier.VerifyToken(raw)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		sub, _ := claims["sub"].(string)
		roles := extractRoles(claims)

		p := auth.Principal{IAMUserID: sub, Roles: roles}
		next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	})
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func extractRoles(claims map[string]any) []string {
	// accepts:
	// - roles: []string / []any
	// - scope: "a b c"
	if v, ok := claims["roles"]; ok {
		switch t := v.(type) {
		case []string:
			return t
		case []any:
			out := make([]string, 0, len(t))
			for _, x := range t {
				if s, ok := x.(string); ok && s != "" {
					out = append(out, s)
				}
			}
			return out
		}
	}
	if v, ok := claims["scope"].(string); ok && v != "" {
		return strings.Fields(v)
	}
	return nil
}
