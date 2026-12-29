package v1

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func NewRouter(server gen.StrictServerInterface, authMiddleware *auth.Middleware, logger *slog.Logger, frontend http.Handler) http.Handler {
	router := chi.NewRouter()
	router.Use(httpx.RouteByEscapedPath)
	router.Use(httpx.NoSniff)
	router.HandleFunc("/healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		if _, err := writer.Write([]byte("ok")); err != nil {
			logger.Warn("write the health response", "error", err)
		}
	})
	router.Mount("/api/v1", NewMux(server, authMiddleware, logger))
	router.HandleFunc("/api/*", func(writer http.ResponseWriter, req *http.Request) {
		if err := httpx.WriteProblem(writer, http.StatusNotFound, "no such route"); err != nil {
			httpx.LogUndelivered(logger, req, err)
		}
	})
	if frontend != nil {
		router.Mount("/", frontend)
	}
	return router
}
