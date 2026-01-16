package config

import "os"

type Config struct {
	Env      string
	HTTPPort string

	DBDSN string

	OdinIssuer   string
	OdinAudience string
	OdinJWKSURL  string
}

func Load() Config {
	return Config{
		Env:      getenv("APP_ENV", "local"),
		HTTPPort: getenv("HTTP_PORT", "8080"),
		DBDSN:    getenv("DB_DSN", ""),

		OdinIssuer:   getenv("ODIN_ISSUER", ""),
		OdinAudience: getenv("ODIN_AUDIENCE", ""),
		OdinJWKSURL:  getenv("ODIN_JWKS_URL", ""),
	}
}

func getenv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}
