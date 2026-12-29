package httpx_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestMaxBodyLimitsRequestBody(t *testing.T) {
	handler := httpx.MaxBody(10)(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		_, err := io.ReadAll(req.Body)
		if err != nil {
			writer.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))

	body := strings.NewReader("this body is longer than ten bytes")
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/", body)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestMaxBodyAllowsSmallBody(t *testing.T) {
	handler := httpx.MaxBody(1024)(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		data, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		writer.WriteHeader(http.StatusOK)
		_, writeErr := writer.Write(data)
		assert.NoError(t, writeErr)
	}))

	body := strings.NewReader("small")
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/", body)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "small", rec.Body.String())
}

func readAll(status *int) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if _, err := io.ReadAll(req.Body); err != nil {
			*status = http.StatusRequestEntityTooLarge
			return
		}
		*status = http.StatusOK
	})
}

func TestMaxBodyNestedLimitReplacesTheOuterOne(t *testing.T) {
	var status int
	handler := httpx.MaxBody(10)(httpx.MaxBody(100)(readAll(&status)))

	req := httptest.NewRequestWithContext(context.Background(), "POST", "/", strings.NewReader(strings.Repeat("a", 50)))
	handler.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, http.StatusOK, status)
}

func TestMaxBodyNestedLimitCanBeSmallerThanTheOuterOne(t *testing.T) {
	var status int
	handler := httpx.MaxBody(100)(httpx.MaxBody(10)(readAll(&status)))

	req := httptest.NewRequestWithContext(context.Background(), "POST", "/", strings.NewReader(strings.Repeat("a", 50)))
	handler.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, status)
}
