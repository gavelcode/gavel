package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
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
	notValid        = "valid"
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
	case errors.As(err, &wrongType) && wrongType.Type != nil:
		return fieldOf(wrongType.Field) + " must be " + expectedOf(wrongType)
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
	return notValid
}

func expectedOf(wrongType *json.UnmarshalTypeError) string {
	expected := kindExpected(wrongType.Type.Kind())
	written, isNumber := strings.CutPrefix(wrongType.Value, "number ")
	if !isNumber {
		return expected
	}
	if low, high, bounded := wholeNumberRange(wrongType.Type); bounded && !strings.ContainsAny(written, ".eE") {
		return fmt.Sprintf("%s from %d to %d", expected, low, high)
	}
	return expected
}

func wholeNumberRange(kind reflect.Type) (int64, uint64, bool) {
	bits := kind.Bits()
	switch kind.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return -1 << (bits - 1), 1<<(bits-1) - 1, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return 0, 1<<bits - 1, true
	}
	return 0, 0, false
}

func kindExpected(kind fmt.Stringer) string {
	switch kind.String() {
	case "string":
		return "text"
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return "a whole number"
	case "float32", "float64":
		return "a number"
	case "bool":
		return "true or false"
	case "slice", "array":
		return "a list"
	case "struct", "map":
		return "an object"
	default:
		return notValid
	}
}
