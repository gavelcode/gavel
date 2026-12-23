package httpx

import (
	"io"
	"net/http"
)

type limitedBody struct {
	io.ReadCloser
	unlimited io.ReadCloser
}

func MaxBody(bytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			source := request.Body
			if limited, ok := source.(*limitedBody); ok {
				source = limited.unlimited
			}
			request.Body = &limitedBody{ReadCloser: http.MaxBytesReader(writer, source, bytes), unlimited: source}
			next.ServeHTTP(writer, request)
		})
	}
}
