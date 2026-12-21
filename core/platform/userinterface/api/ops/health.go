package ops

import (
	"context"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

type Handler struct{}

func New() *Handler { return &Handler{} }

func (*Handler) GetHealth(_ context.Context, _ gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return gen.GetHealth200JSONResponse{Status: gen.Ok}, nil
}
