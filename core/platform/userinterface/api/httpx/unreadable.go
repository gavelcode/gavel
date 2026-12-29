package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

const (
	unreadableBody  = "the body cannot be read"
	emptyBody       = "the body is empty: send a JSON document"
	notJSON         = "the body is not valid JSON"
	invalidEmailEnd = ": failed to pass regex validation"
)

func Unreadable(err error) string {
	var param *gen.InvalidParamFormatError
	var required *gen.RequiredParamError
	var header *gen.RequiredHeaderError
	var unmarshaling *gen.UnmarshalingParamError
	var tooMany *gen.TooManyValuesForParamError
	switch {
	case errors.As(err, &param):
		return param.ParamName + " must be " + expectedBy(param.Err)
	case errors.As(err, &required):
		return required.ParamName + " is required"
	case errors.As(err, &header):
		return "the header " + header.ParamName + " is required"
	case errors.As(err, &unmarshaling):
		return unmarshaling.ParamName + " is not valid"
	case errors.As(err, &tooMany):
		return tooMany.ParamName + " must be given once"
	}
	return unreadableBodyText(err)
}

func unreadableBodyText(err error) string {
	var wrongType *json.UnmarshalTypeError
	var syntax *json.SyntaxError
	switch {
	case errors.Is(err, io.EOF):
		return emptyBody
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &syntax):
		return notJSON
	case errors.As(err, &wrongType):
		return fieldOf(wrongType.Field) + " must be " + kindExpected(wrongType.Type)
	}
	if name, found := strings.CutSuffix(innermost(err).Error(), invalidEmailEnd); found {
		return fieldOf(name) + " is not a valid email"
	}
	return unreadableBody
}

func fieldOf(path string) string {
	if path == "" {
		return "the body"
	}
	return path
}

func innermost(err error) error {
	for {
		inner := errors.Unwrap(err)
		if inner == nil {
			return err
		}
		err = inner
	}
}

func expectedBy(err error) string {
	var number *strconv.NumError
	if errors.As(err, &number) {
		switch number.Func {
		case "ParseInt", "ParseUint":
			return "a whole number"
		case "ParseFloat":
			return "a number"
		case "ParseBool":
			return "true or false"
		}
	}
	if strings.Contains(err.Error(), "UUID") {
		return "an id"
	}
	return "valid"
}

func kindExpected(kind reflect.Type) string {
	if kind == nil {
		return "valid"
	}
	switch kind.Kind() {
	case reflect.String:
		return "text"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "a whole number"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Bool:
		return "true or false"
	case reflect.Slice, reflect.Array:
		return "a list"
	case reflect.Struct, reflect.Map:
		return "an object"
	default:
		return "valid"
	}
}
