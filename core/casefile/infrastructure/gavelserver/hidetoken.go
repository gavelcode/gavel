package gavelserver

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

const shortestToken = 12

type withoutTheToken struct {
	next  http.RoundTripper
	forms *strings.Replacer
}

func hidingTheToken(next http.RoundTripper, token string) http.RoundTripper {
	if len(token) < shortestToken {
		return next
	}
	return withoutTheToken{next: next, forms: formsOf(token)}
}

func formsOf(token string) *strings.Replacer {
	seen := map[string]bool{}
	var pairs []string
	for _, form := range []string{
		token,
		url.QueryEscape(token),
		url.PathEscape(token),
		strings.ReplaceAll(token, "_", "%5F"),
		strings.ReplaceAll(token, "_", "%5f"),
	} {
		if !seen[form] {
			seen[form] = true
			pairs = append(pairs, form, tokentext.Hidden)
		}
	}
	return strings.NewReplacer(pairs...)
}

func (transport withoutTheToken) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := transport.next.RoundTrip(req)
	if err != nil {
		return nil, hiddenError{text: transport.forms.Replace(err.Error()), cause: err}
	}
	for name, values := range resp.Header {
		for index, value := range values {
			values[index] = transport.forms.Replace(value)
		}
		resp.Header[name] = values
	}
	body, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, hiddenError{text: transport.forms.Replace(readErr.Error()), cause: readErr}
	}
	if closeErr != nil {
		return nil, hiddenError{text: transport.forms.Replace(closeErr.Error()), cause: closeErr}
	}
	body = []byte(transport.forms.Replace(string(body)))
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	resp.TransferEncoding = nil
	return resp, nil
}

type hiddenError struct {
	text  string
	cause error
}

func (e hiddenError) Error() string { return e.text }
func (e hiddenError) Unwrap() error { return e.cause }
