package gavelserver_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

const sentValue = "gav_Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7Zq7x"

func repeating(t *testing.T, answer func(writer http.ResponseWriter, r *http.Request, said string)) *gavelserver.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, r *http.Request) {
		answer(writer, r, r.Header.Get("Authorization"))
	}))
	t.Cleanup(server.Close)
	client, err := gavelserver.New(server.URL, sentValue)
	require.NoError(t, err)
	return client
}

func problemSaying(t *testing.T, status int, said string) func(http.ResponseWriter, *http.Request, string) {
	t.Helper()
	return func(writer http.ResponseWriter, _ *http.Request, auth string) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(status)
		say(t, writer, fmt.Sprintf(`{"type":"about:blank","title":"refused","status":%d,"detail":"%s %s"}`, status, said, auth))
	}
}

func TestAnAnswerNeverCarriesTheTokenThatWasSent(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		client := repeating(t, problemSaying(t, status, "I received"))

		_, err := client.FindProject(context.Background(), "core")

		require.Error(t, err, status)
		assert.NotContains(t, err.Error(), "Zq7Zq7", status)
		assert.Contains(t, err.Error(), "I received", status)
		assert.Contains(t, err.Error(), tokentext.Hidden, status)
	}
}

func TestAnAnswerThatCarriesTheTokenInAnotherFormIsHiddenToo(t *testing.T) {
	client := repeating(t, func(writer http.ResponseWriter, r *http.Request, auth string) {
		encoded := strings.ReplaceAll(strings.TrimPrefix(auth, "Bearer "), "_", "%5F")
		problemSaying(t, 500, "encoded "+encoded)(writer, r, "")
	})

	_, err := client.FindProject(context.Background(), "core")

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "Zq7Zq7")
	assert.Contains(t, err.Error(), "encoded")
}

func TestAHeaderOfTheAnswerNeverCarriesTheTokenThatWasSent(t *testing.T) {
	client := repeating(t, func(writer http.ResponseWriter, r *http.Request, auth string) {
		writer.Header().Set("X-Echo", auth)
		writer.Header().Set("Content-Type", "text/html")
		writer.WriteHeader(http.StatusBadGateway)
		say(t, writer, "<html>"+auth+"</html>")
	})

	_, err := client.FindProject(context.Background(), "core")

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "Zq7Zq7")
}

func TestARedirectNeverShowsTheTokenThatWasSentInItsAddress(t *testing.T) {
	for _, target := range []string{"/landing/TOKEN", "http://TOKEN.localhost:1/landing", "http://TOKEN:x@127.0.0.1:1/landing", "/landing?t=TOKEN"} {
		client := repeating(t, func(writer http.ResponseWriter, r *http.Request, auth string) {
			if strings.HasPrefix(r.URL.Path, "/landing") {
				writer.Header().Set("Content-Type", "text/html")
				say(t, writer, "<html>hello</html>")
				return
			}
			writer.Header().Set("Location", strings.ReplaceAll(target, "TOKEN", strings.TrimPrefix(auth, "Bearer ")))
			writer.WriteHeader(http.StatusFound)
		})

		_, err := client.FindProject(context.Background(), "core")

		require.Error(t, err, target)
		assert.NotContains(t, err.Error(), "Zq7Zq7", target)
	}
}

func TestAnAnswerThatDoesNotRepeatTheTokenIsReadAsItWas(t *testing.T) {
	client := repeating(t, problemSaying(t, http.StatusForbidden, "missing scope"))

	_, err := client.FindProject(context.Background(), "core")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing scope")
	assert.Contains(t, err.Error(), "403")
}

func say(t *testing.T, writer io.Writer, text string) {
	t.Helper()
	_, err := io.WriteString(writer, text)
	assert.NoError(t, err)
}
