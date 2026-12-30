package httpx

import (
	"log/slog"
	"net/http"
)

const crossOriginDetail = "the request came from a page of another origin; the API takes orders only from its own web or from a client that is not a browser"

func RejectCrossOrigin(logger *slog.Logger) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if err := WriteProblem(writer, http.StatusForbidden, crossOriginDetail); err != nil {
			LogUndelivered(logger, req, err)
		}
	}))
	return protection.Handler
}
