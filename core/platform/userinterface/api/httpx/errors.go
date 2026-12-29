package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/usegavel/gavel/core/platform/application/apperr"
)

const (
	statusClientClosedRequest = 499
	unstorableTextDetail      = "the request has text that cannot be stored: NUL characters and bytes that are not valid UTF-8 are not accepted"
)

func StatusOf(err error) (int, string, bool) {
	kind, reason, ok := apperr.ReasonOf(err)
	if !ok {
		return 0, "", false
	}
	switch kind {
	case apperr.Validation:
		return http.StatusBadRequest, inTheWordsOfThePerson(whatIsWrong(err, reason)), true
	case apperr.NotFound:
		return http.StatusNotFound, reason, true
	case apperr.Conflict:
		return http.StatusConflict, reason, true
	case apperr.Forbidden:
		return http.StatusForbidden, reason, true
	case apperr.Internal:
		return 0, "", false
	}
	return 0, "", false
}

func whatIsWrong(err error, kindText string) string {
	if at := strings.Index(err.Error(), kindText); at >= 0 {
		return err.Error()[at:]
	}
	return kindText
}

func Reason(err error) string {
	kind, reason, ok := apperr.ReasonOf(err)
	if !ok {
		return err.Error()
	}
	if kind == apperr.Validation {
		return inTheWordsOfThePerson(err.Error())
	}
	if at := strings.Index(err.Error(), reason); at >= 0 {
		return err.Error()[at:]
	}
	return reason
}

func inTheWordsOfThePerson(text string) string {
	segments := strings.Split(text, ": ")
	kept := make([]string, 0, len(segments))
	for at, segment := range segments {
		if namesTheRequest(segment) {
			continue
		}
		if at < len(segments)-1 {
			segment = strings.TrimPrefix(segment, "invalid ")
		}
		kept = append(kept, segment)
	}
	if len(kept) == 0 {
		return text
	}
	return strings.Join(withoutRepeats(kept), ": ")
}

func withoutRepeats(segments []string) []string {
	distinct := make([]string, 0, len(segments))
	for at, segment := range segments {
		if at < len(segments)-1 && endsWithWords(segment, segments[at+1]) {
			continue
		}
		distinct = append(distinct, segment)
	}
	return distinct
}

func endsWithWords(segment, tail string) bool {
	return segment == tail || strings.HasSuffix(segment, " "+tail)
}

func namesTheRequest(segment string) bool {
	return strings.HasPrefix(segment, "invalid ") &&
		(strings.HasSuffix(segment, " command") || strings.HasSuffix(segment, " query"))
}

func ResponseErrorHandler(logger *slog.Logger, isUnstorableText func(error) bool) func(http.ResponseWriter, *http.Request, error) {
	requireLogger(logger)
	if isUnstorableText == nil {
		panic("httpx: the question about unstorable text is required")
	}
	return func(writer http.ResponseWriter, req *http.Request, err error) {
		if status, detail, ok := StatusOf(err); ok {
			logger.Warn("request refused", "status", status, "method", req.Method, "path", req.URL.Path, "err", err)
			if writeErr := WriteProblem(writer, status, detail); writeErr != nil {
				LogUndelivered(logger, req, writeErr)
			}
			return
		}
		if isUnstorableText(err) {
			logger.Warn("request refused", "status", http.StatusBadRequest, "method", req.Method, "path", req.URL.Path, "err", err)
			if writeErr := WriteProblem(writer, http.StatusBadRequest, unstorableTextDetail); writeErr != nil {
				LogUndelivered(logger, req, writeErr)
			}
			return
		}
		WriteInternal(logger, writer, req, err)
	}
}

func WriteInternal(logger *slog.Logger, writer http.ResponseWriter, req *http.Request, err error) {
	requireLogger(logger)
	if errors.Is(err, context.Canceled) && req.Context().Err() != nil {
		logger.Debug("request cancelled", "method", req.Method, "path", req.URL.Path)
		if writeErr := WriteProblem(writer, statusClientClosedRequest, "request cancelled"); writeErr != nil {
			LogUndelivered(logger, req, writeErr)
		}
		return
	}
	reference := newReference()
	logger.Error("internal error", "reference", reference, "method", req.Method, "path", req.URL.Path, "err", err)
	if writeErr := writeInternal(writer, reference); writeErr != nil {
		LogUndelivered(logger, req, writeErr)
	}
}

func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	requireLogger(logger)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				if aborted, isError := recovered.(error); isError && errors.Is(aborted, http.ErrAbortHandler) {
					panic(recovered)
				}
				reference := newReference()
				logger.Error("panic in handler", "reference", reference, "method", req.Method, "path", req.URL.Path,
					"panic", recovered, "stack", string(debug.Stack()))
				if writeErr := writeInternal(writer, reference); writeErr != nil {
					LogUndelivered(logger, req, writeErr)
				}
			}()
			next.ServeHTTP(writer, req)
		})
	}
}

func writeInternal(writer http.ResponseWriter, reference string) error {
	return WriteProblem(writer, http.StatusInternalServerError, "internal error, reference "+reference)
}

func requireLogger(logger *slog.Logger) {
	if logger == nil {
		panic("httpx: logger is required")
	}
}

func newReference() string {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		panic("httpx: random reference: " + err.Error())
	}
	return hex.EncodeToString(raw)
}
