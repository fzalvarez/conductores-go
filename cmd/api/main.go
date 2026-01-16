package main

// @title           Conductores API
// @version         1.0
// @description     API para gestión de conductores y reclutamiento
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.email  support@odyssoft.com

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.

import (
	"log"
	"net/http"
	"os"

	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/config"
	"conductores/internal/ports/router"
)

func main() {
	cfg := config.Load()

	store, err := postgres.New(cfg.DBDSN)
	if err != nil {
		log.Println("db error:", err)
		os.Exit(1)
	}
	defer store.Close()

	h := router.NewRouter(router.Deps{
		Config: cfg,
		Store:  store,
	})

	addr := ":" + cfg.HTTPPort
	log.Printf("conductores api listening on %s", addr)
	if err := http.ListenAndServe(addr, h); err != nil {
		log.Println("server error:", err)
		os.Exit(1)
	}
}
