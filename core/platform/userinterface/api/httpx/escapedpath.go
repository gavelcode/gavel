package httpx

import (
	"net/http"
	"net/url"
)

func RouteByEscapedPath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		routed := req.Clone(req.Context())
		routed.URL = &url.URL{
			Scheme:     req.URL.Scheme,
			Opaque:     req.URL.Opaque,
			User:       req.URL.User,
			Host:       req.URL.Host,
			Path:       req.URL.Path,
			RawPath:    req.URL.EscapedPath(),
			ForceQuery: req.URL.ForceQuery,
			RawQuery:   req.URL.RawQuery,
			Fragment:   req.URL.Fragment,
		}
		next.ServeHTTP(writer, routed)
	})
}
