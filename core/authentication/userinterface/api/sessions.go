package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type sessionCreated struct {
	me      gen.Me
	cookie  auth.SessionCookie
	token   string
	expires time.Time
}

func (r sessionCreated) VisitCreateSessionResponse(w http.ResponseWriter) error {
	r.cookie.Set(w, r.token, r.expires)
	if err := gen.CreateSession200JSONResponse(r.me).VisitCreateSessionResponse(w); err != nil {
		return fmt.Errorf("write session response: %w", err)
	}
	return nil
}

type sessionDeleted struct {
	cookie auth.SessionCookie
}

func (r sessionDeleted) VisitDeleteCurrentSessionResponse(w http.ResponseWriter) error {
	r.cookie.Clear(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type passwordChanged struct {
	cookie auth.SessionCookie
}

func (r passwordChanged) VisitChangeMyPasswordResponse(w http.ResponseWriter) error {
	r.cookie.Clear(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
