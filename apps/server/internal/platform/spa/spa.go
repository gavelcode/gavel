package spa

import (
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

const assetsFolder = "assets/"

var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".map":         "application/json",
	".json":        "application/json",
	".svg":         "image/svg+xml",
	".ico":         "image/x-icon",
	".png":         "image/png",
	".webp":        "image/webp",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".webmanifest": "application/manifest+json",
}

func setContentType(writer http.ResponseWriter, file string) {
	if contentType, ok := contentTypes[strings.ToLower(path.Ext(file))]; ok {
		writer.Header().Set("Content-Type", contentType)
	}
}

func Handler(frontend fs.FS, logger *slog.Logger) http.Handler {
	if logger == nil {
		panic("spa: logger is required")
	}
	refuse := func(writer http.ResponseWriter, req *http.Request, status int, detail string) {
		if err := httpx.WriteProblem(writer, status, detail); err != nil {
			httpx.LogUndelivered(logger, req, err)
		}
	}
	fileServer := http.FileServer(http.FS(frontend))
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			writer.Header().Set("Allow", "GET, HEAD")
			refuse(writer, req, http.StatusMethodNotAllowed, "this address answers GET and HEAD only")
			return
		}
		if req.URL.Path == "/api" || strings.HasPrefix(req.URL.Path, "/api/") {
			refuse(writer, req, http.StatusNotFound, "no such route")
			return
		}
		name := strings.TrimPrefix(req.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}

		if _, err := fs.Stat(frontend, name); err == nil {
			setContentType(writer, name)
			fileServer.ServeHTTP(writer, req)
			return
		}

		if strings.HasPrefix(name, assetsFolder) {
			refuse(writer, req, http.StatusNotFound, "no such file")
			return
		}

		req.URL.Path = "/"
		setContentType(writer, "index.html")
		fileServer.ServeHTTP(writer, req)
	})
}
