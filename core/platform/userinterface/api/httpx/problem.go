package httpx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

func NewProblem(status int, title string) gen.Problem {
	return gen.Problem{
		Type:              "about:blank",
		Title:             title,
		Status:            int32(status),
		Detail:            nil,
		Instance:          nil,
		MissingPermission: nil,
	}
}

func BadRequest(detail string) gen.BadRequestJSONResponse {
	return gen.BadRequestJSONResponse(NewProblem(http.StatusBadRequest, detail))
}

func Unauthorized(detail string) gen.UnauthorizedJSONResponse {
	return gen.UnauthorizedJSONResponse(NewProblem(http.StatusUnauthorized, detail))
}

func InvalidCredentials(detail string) gen.InvalidCredentialsJSONResponse {
	return gen.InvalidCredentialsJSONResponse(NewProblem(http.StatusUnauthorized, detail))
}

func CurrentPasswordIncorrect(detail string) gen.CurrentPasswordIncorrectJSONResponse {
	return gen.CurrentPasswordIncorrectJSONResponse(NewProblem(http.StatusUnauthorized, detail))
}

func NotFound(detail string) gen.NotFoundJSONResponse {
	return gen.NotFoundJSONResponse(NewProblem(http.StatusNotFound, detail))
}

func Forbidden(detail string) gen.ForbiddenJSONResponse {
	prob := NewProblem(http.StatusForbidden, http.StatusText(http.StatusForbidden))
	missing := true
	prob.MissingPermission = &missing
	prob.Detail = &detail
	return gen.ForbiddenJSONResponse(prob)
}

func WriteProblem(writer http.ResponseWriter, status int, detail string) error {
	return writeProblem(writer, NewProblem(status, http.StatusText(status)), detail)
}

func LogUndelivered(logger *slog.Logger, req *http.Request, err error) {
	requireLogger(logger)
	logger.Debug("the response was not delivered", "method", req.Method, "path", req.URL.Path, "err", err)
}

func WriteMissingPermission(writer http.ResponseWriter, detail string) error {
	prob := NewProblem(http.StatusForbidden, http.StatusText(http.StatusForbidden))
	missing := true
	prob.MissingPermission = &missing
	return writeProblem(writer, prob, detail)
}

func writeProblem(writer http.ResponseWriter, prob gen.Problem, detail string) error {
	if detail != "" {
		prob.Detail = &detail
	}
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(prob); err != nil {
		http.Error(writer, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return fmt.Errorf("encode the problem: %w", err)
	}
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(int(prob.Status))
	if _, err := body.WriteTo(writer); err != nil {
		return fmt.Errorf("write the problem: %w", err)
	}
	return nil
}
