package router

import (
	"net/http"

	"conductores/internal/adapters/auth/odin"
	"conductores/internal/adapters/storage/postgres"
	"conductores/internal/config"
	"conductores/internal/middleware"
	httphandlers "conductores/internal/ports/http"

	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "conductores/docs" // Importar docs generados
)

type Deps struct {
	Config config.Config
	Store  *postgres.Store
}

func NewRouter(deps Deps) http.Handler {
	r := chi.NewRouter()

	// middleware
	r.Use(middleware.Recover)
	r.Use(middleware.RequestID)

	verifier := odin.NewVerifier(deps.Config.OdinIssuer, deps.Config.OdinAudience, deps.Config.OdinJWKSURL)
	r.Use(middleware.NewAuthContext(deps.Config.Env, verifier).Wrap)

	// health
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Swagger documentation
	r.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))

	// handlers
	dh := &httphandlers.DriverHandler{Store: deps.Store}
	sh := &httphandlers.SearchHandler{Store: deps.Store}
	ch := &httphandlers.CompanyHandler{Store: deps.Store}
	rh := &httphandlers.RecruitingHandler{Store: deps.Store}
	ratingHandler := &httphandlers.RatingHandler{Store: deps.Store}
	ph := &httphandlers.PrivacyHandler{Store: deps.Store}
	eh := &httphandlers.ExportHandler{Store: deps.Store}
	me := &httphandlers.MeHandler{Store: deps.Store}
	pubSearch := &httphandlers.PublicSearchHandler{Store: deps.Store}

	r.Route("/api/v1", func(r chi.Router) {
		httphandlers.RegisterDriverRoutes(r, dh)
		httphandlers.RegisterSearchRoutes(r, sh)
		httphandlers.RegisterCompanyRoutes(r, ch)
		httphandlers.RegisterRecruitingRoutes(r, rh)
		httphandlers.RegisterPrivacyRoutes(r, ph)
		httphandlers.RegisterExportRoutes(r, eh)
		httphandlers.RegisterMeRoutes(r, me)
		httphandlers.RegisterPublicSearchRoutes(r, pubSearch)
		httphandlers.RegisterRatingRoutes(r, ratingHandler)
	})

	return r
}
