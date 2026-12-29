package gavelserver

import (
	"fmt"
	"net/http"

	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
)

func notThere(status int, raw *http.Response, problem *gavelapi.Problem) (bool, error) {
	if status != http.StatusNotFound {
		return false, nil
	}
	if problem != nil && problem.Status == http.StatusNotFound && problem.Title != "" {
		return true, nil
	}
	return false, fmt.Errorf("%s answered 404 without the problem document of the API: that address is not a gavel server, or something in front of it answered", addressAsked(raw))
}

func addressAsked(raw *http.Response) string {
	if raw == nil || raw.Request == nil || raw.Request.URL == nil {
		return "the server"
	}
	return raw.Request.URL.String()
}
