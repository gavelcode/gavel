package main

import (
	"log/slog"

	"github.com/usegavel/gavel/core/platform/application/apperr"
)

type refused struct {
	reason string
	cause  error
}

func (r *refused) Error() string { return r.reason }

func (r *refused) Unwrap() error { return r.cause }

func refusal(logger *slog.Logger, err error) error {
	if err == nil {
		return nil
	}
	kind, reason, classified := apperr.ReasonOf(err)
	if !classified || kind == apperr.Internal || kind == apperr.Validation {
		return err
	}
	logger.Warn("command refused", "err", err)
	return &refused{reason: reason, cause: err}
}
