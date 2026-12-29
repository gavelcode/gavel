package httpx_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestUnreadableNeverSaysAGoWord(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"end of body":      {fmt.Errorf("can't decode JSON body: %w", io.EOF), "the body is empty: send a JSON document"},
		"cut body":         {fmt.Errorf("can't decode JSON body: %w", io.ErrUnexpectedEOF), "the body is not valid JSON"},
		"something odd":    {errors.New("a *pq.Error in storage.go"), "the body cannot be read"},
		"required param":   {&gen.RequiredParamError{ParamName: "path"}, "path is required"},
		"param many times": {&gen.TooManyValuesForParamError{ParamName: "limit", Count: 2}, "limit must be given once"},
		"other param":      {&gen.InvalidParamFormatError{ParamName: "since", Err: errors.New("parsing time")}, "since must be valid"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, testCase.want, httpx.Unreadable(testCase.err))
		})
	}
}
