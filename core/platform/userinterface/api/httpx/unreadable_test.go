package httpx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestUnreadableSaysTheRangeOfAWholeNumberThatDoesNotFit(t *testing.T) {
	type body struct {
		Number int32  `json:"number"`
		Size   uint8  `json:"size"`
		Count  int64  `json:"count"`
		Name   string `json:"name"`
	}
	cases := map[string]struct {
		document string
		want     string
	}{
		"past the biggest":     {`{"number":2147483648}`, "number must be a whole number from -2147483648 to 2147483647"},
		"below the smallest":   {`{"number":-2147483649}`, "number must be a whole number from -2147483648 to 2147483647"},
		"far past":             {`{"number":9999999999999999999}`, "number must be a whole number from -2147483648 to 2147483647"},
		"unsigned below zero":  {`{"size":-1}`, "size must be a whole number from 0 to 255"},
		"with a fraction":      {`{"number":1.5}`, "number must be a whole number"},
		"text":                 {`{"number":"one"}`, "number must be a whole number"},
		"past a 64 bit number": {`{"count":9223372036854775808}`, "count must be a whole number from -9223372036854775808 to 9223372036854775807"},
		"not a number":         {`{"name":5}`, "name must be text"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var parsed body
			err := json.Unmarshal([]byte(testCase.document), &parsed)
			require.Error(t, err)

			assert.Equal(t, testCase.want, httpx.Unreadable(err))
		})
	}
}
