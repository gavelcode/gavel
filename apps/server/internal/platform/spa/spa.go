package spa

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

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

func Handler(frontend fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(frontend))
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		name := strings.TrimPrefix(req.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}

		if _, err := fs.Stat(frontend, name); err == nil {
			setContentType(writer, name)
			fileServer.ServeHTTP(writer, req)
			return
		}

		req.URL.Path = "/"
		setContentType(writer, "index.html")
		fileServer.ServeHTTP(writer, req)
	})
}
