package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

var leakedQuery = "pq: relation \"secret_table\" does not exist"

func neverRefused(error) bool { return false }

func newLogger() (*slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	return slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})), &out
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body
}

func TestStatusOfMapsEveryKnownKind(t *testing.T) {
	tests := []struct {
		name string
		kind failure.Kind
		want int
	}{
		{name: "validation", kind: failure.Validation, want: http.StatusBadRequest},
		{name: "notFound", kind: failure.NotFound, want: http.StatusNotFound},
		{name: "conflict", kind: failure.Conflict, want: http.StatusConflict},
		{name: "forbidden", kind: failure.Forbidden, want: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, detail, ok := httpx.StatusOf(failure.New("the reason", tt.kind))

			assert.True(t, ok)
			assert.Equal(t, tt.want, status)
			assert.Equal(t, "the reason", detail)
		})
	}
}

func TestStatusOfSaysOnlyWhatTheClassifiedErrorSays(t *testing.T) {
	wrapped := fmt.Errorf("query %s: %w", leakedQuery, failure.New("project not found", failure.NotFound))

	status, detail, ok := httpx.StatusOf(wrapped)

	assert.True(t, ok)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "project not found", detail)
}

func TestStatusOfRefusesUnclassifiedErrors(t *testing.T) {
	_, _, ok := httpx.StatusOf(errors.New(leakedQuery))

	assert.False(t, ok)
}

func TestResponseErrorHandlerAnswersTheKindOfTheError(t *testing.T) {
	logger, logs := newLogger()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)

	httpx.ResponseErrorHandler(logger, neverRefused)(rec, req, failure.New("nothing here", failure.NotFound))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "nothing here", decodeProblem(t, rec)["detail"])
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "status=404")
	assert.Contains(t, logs.String(), "method=GET")
	assert.Contains(t, logs.String(), "path=/x")
	assert.Contains(t, logs.String(), "nothing here")
}

func TestResponseErrorHandlerLogsTheWholeErrorOfAKnownKind(t *testing.T) {
	logger, logs := newLogger()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)

	httpx.ResponseErrorHandler(logger, neverRefused)(rec, req, fmt.Errorf("load stored project row 42: %w", failure.New("invalid project", failure.Validation)))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.NotContains(t, rec.Body.String(), "row 42")
	assert.Contains(t, logs.String(), "load stored project row 42")
}

func TestResponseErrorHandlerHidesUnexpectedErrorsBehindAReference(t *testing.T) {
	logger, logs := newLogger()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/things", nil)

	httpx.ResponseErrorHandler(logger, neverRefused)(rec, req, errors.New(leakedQuery))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret_table")
	detail, _ := decodeProblem(t, rec)["detail"].(string)
	require.Contains(t, detail, "internal error, reference ")
	reference := detail[len("internal error, reference "):]
	assert.NotEmpty(t, reference)
	assert.Contains(t, logs.String(), reference)
	assert.Contains(t, logs.String(), "secret_table")
	assert.Contains(t, logs.String(), "POST")
	assert.Contains(t, logs.String(), "/api/v1/things")
}

func TestResponseErrorHandlerGivesEachFailureItsOwnReference(t *testing.T) {
	logger, _ := newLogger()
	handler := httpx.ResponseErrorHandler(logger, neverRefused)
	references := map[string]bool{}
	for range 5 {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil), errors.New("boom"))
		references[decodeProblem(t, rec)["detail"].(string)] = true
	}

	assert.Len(t, references, 5)
}

func TestResponseErrorHandlerDoesNotLogACancelledRequestAsAnError(t *testing.T) {
	logger, logs := newLogger()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/x", nil)

	httpx.ResponseErrorHandler(logger, neverRefused)(rec, req, fmt.Errorf("load: %w", context.Canceled))

	assert.NotContains(t, logs.String(), "level=ERROR")
	assert.NotContains(t, rec.Body.String(), "load")
}

func TestResponseErrorHandlerAnswers400WhenTheStoreRefusedTheText(t *testing.T) {
	logger, logs := newLogger()
	refused := errors.New("SQLSTATE 22021 in table secret_table")
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/x", nil)

	httpx.ResponseErrorHandler(logger, func(err error) bool { return errors.Is(err, refused) })(rec, req, fmt.Errorf("save: %w", refused))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	detail, _ := decodeProblem(t, rec)["detail"].(string)
	assert.Contains(t, detail, "UTF-8")
	assert.Contains(t, detail, "NUL")
	assert.NotContains(t, rec.Body.String(), "secret_table")
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "request refused")
	assert.Contains(t, logs.String(), "status=400")
	assert.Contains(t, logs.String(), "secret_table")
	assert.NotContains(t, logs.String(), "internal error")
}

func TestResponseErrorHandlerRequiresTheQuestionAboutUnstorableText(t *testing.T) {
	logger, _ := newLogger()

	assert.Panics(t, func() { httpx.ResponseErrorHandler(logger, nil) })
}

func TestResponseErrorHandlerRequiresALogger(t *testing.T) {
	assert.Panics(t, func() { httpx.ResponseErrorHandler(nil, neverRefused) })
}

func TestRecovererAnswersAPanicLikeAnyOtherInternalError(t *testing.T) {
	logger, logs := newLogger()
	handler := httpx.Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(leakedQuery)
	}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/boom", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret_table")
	detail, _ := decodeProblem(t, rec)["detail"].(string)
	require.Contains(t, detail, "internal error, reference ")
	assert.Contains(t, logs.String(), detail[len("internal error, reference "):])
	assert.Contains(t, logs.String(), "secret_table")
}

func TestRecovererLetsTheServerAbortAHandler(t *testing.T) {
	logger, _ := newLogger()
	handler := httpx.Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil))
	})
}

func TestRecovererRequiresALogger(t *testing.T) {
	assert.Panics(t, func() { httpx.Recoverer(nil) })
}

func TestReasonOfAConflictIsWhatFollowsTheKindNotThePathToIt(t *testing.T) {
	err := fmt.Errorf("judge: save case file: %w: send the run again", failure.New("case file was changed", failure.Conflict))

	assert.Equal(t, "case file was changed: send the run again", httpx.Reason(err))
}

func TestReasonOfAValidationKeepsTheFieldAndTheLastReasonOnly(t *testing.T) {
	err := fmt.Errorf("run branch: %w: has a control character", failure.New("invalid pleading", failure.Validation))

	assert.Equal(t, "run branch: pleading: has a control character", httpx.Reason(err))
}

func TestReasonOfAValidationDropsTheNameOfTheCommand(t *testing.T) {
	inner := fmt.Errorf("%w: must be member or admin", failure.New("invalid role", failure.Validation))
	err := fmt.Errorf("%w: %w", failure.New("invalid change member command", failure.Validation), inner)

	assert.Equal(t, "role: must be member or admin", httpx.Reason(err))
}

func TestReasonOfAnErrorWithoutKindIsItsText(t *testing.T) {
	assert.Equal(t, "plain", httpx.Reason(errors.New("plain")))
}

func TestStatusOfAValidationSaysItInTheWordsOfThePerson(t *testing.T) {
	err := fmt.Errorf("build the query: %w: gavelspace name: must not be a dot", failure.New("invalid query", failure.Validation))

	status, detail, ok := httpx.StatusOf(err)

	assert.True(t, ok)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "gavelspace name: must not be a dot", detail)
}

func TestReasonOfAValidationKeepsTheMeaningOfTheRefusal(t *testing.T) {
	cases := map[string]struct{ text, want string }{
		"command":            {"invalid change member command: invalid role: must be member or admin", "role: must be member or admin"},
		"query":              {"invalid list query: gavelspace name: must not be a dot", "gavelspace name: must not be a dot"},
		"only the field":     {"invalid role", "invalid role"},
		"only the query":     {"invalid x query", "invalid x query"},
		"only the command":   {"invalid x command", "invalid x command"},
		"field and reason":   {"invalid pleading: has a control character", "pleading: has a control character"},
		"a quoted value":     {`invalid role: "invalid x query" is not a role`, `role: "invalid x query" is not a role`},
		"query then a field": {"invalid x query: invalid role: unknown", "role: unknown"},
		"same field twice":   {"email: email: domain must contain a dot", "email: domain must contain a dot"},
		"field then reason":  {"password: password: password must not be blank", "password: password must not be blank"},
		"words before field": {"new user: user: display name has more than 100 characters", "user: display name has more than 100 characters"},
		"project":            {"new project: project: key must be 1-64 characters", "project: key must be 1-64 characters"},
		"invalid new user":   {"invalid new user: invalid user: display name is blank", "user: display name is blank"},
		"alike ending only":  {"superuser: user: must exist", "superuser: user: must exist"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, httpx.Reason(failure.New(failure.Message(tc.text), failure.Validation)))
		})
	}
}

func TestResponseErrorHandlerLogsAResponseThatNobodyReceived(t *testing.T) {
	logger, logs := newLogger()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)

	httpx.ResponseErrorHandler(logger, neverRefused)(&goneClient{header: http.Header{}}, req, failure.New("nothing here", failure.NotFound))

	assert.Contains(t, logs.String(), "level=DEBUG")
	assert.Contains(t, logs.String(), "the response was not delivered")
	assert.Contains(t, logs.String(), "path=/x")
	assert.Contains(t, logs.String(), "broken pipe")
}
