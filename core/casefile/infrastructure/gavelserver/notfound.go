package gavelserver

import (
	"fmt"
	"mime"
	"net/http"

	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
)

const problemMediaType = "application/problem+json"

func notThere(status int, raw *http.Response, problem *gavelapi.Problem) (bool, error) {
	if status != http.StatusNotFound {
		return false, nil
	}
	if problem != nil && raw != nil && isProblemDocument(raw.Header.Get("Content-Type")) {
		return true, nil
	}
	return false, fmt.Errorf("%s answered 404 without the %s document of the API: that address is not a gavel server, or something in front of it answered", addressAsked(raw), problemMediaType)
}

func isProblemDocument(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == problemMediaType
}

func addressAsked(raw *http.Response) string {
	if raw == nil || raw.Request == nil || raw.Request.URL == nil {
		return "the server"
	}
	return raw.Request.URL.String()
}
