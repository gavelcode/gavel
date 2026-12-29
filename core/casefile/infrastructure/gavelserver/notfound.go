package gavelserver

import (
	"fmt"
	"mime"
	"net/http"
	"strings"

	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
)

func notThere(status int, raw *http.Response, problem *gavelapi.Problem) (bool, error) {
	if status != http.StatusNotFound {
		return false, nil
	}
	if problem != nil && problem.Status == http.StatusNotFound && problem.Title != "" {
		return true, nil
	}
	return false, notAGavelServer(addressAsked(raw), status)
}

func notAGavelServer(address string, status int) error {
	return fmt.Errorf("%s answered %d without the problem document of the API: that address is not a gavel server, or something in front of it answered", address, status)
}

type onlyTheAPI struct {
	next http.RoundTripper
}

func (transport onlyTheAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := transport.next.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("send the request: %w", err)
	}
	if resp.StatusCode == http.StatusNoContent || isJSON(resp.Header.Get("Content-Type")) || (resp.StatusCode >= http.StatusBadRequest && resp.ContentLength == 0) {
		return resp, nil
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		return nil, fmt.Errorf("close the answer of %s: %w", req.URL, closeErr)
	}
	return nil, notAGavelServer(req.URL.String(), resp.StatusCode)
}

func isJSON(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mediaType == "application/json" || strings.HasSuffix(mediaType, "+json"))
}

func addressAsked(raw *http.Response) string {
	if raw == nil || raw.Request == nil || raw.Request.URL == nil {
		return "the server"
	}
	return raw.Request.URL.String()
}
