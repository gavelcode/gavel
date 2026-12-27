package wire

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type Number interface {
	~int32 | ~float64
}

type Required[T Number] struct {
	value T
	sent  bool
}

func Of[T Number](value T) Required[T] {
	return Required[T]{value: value, sent: true}
}

func (r Required[T]) Get() (T, bool) {
	return r.value, r.sent
}

func (r *Required[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*r = Required[T]{}
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("read a number: %w", err)
	}
	*r = Of(value)
	return nil
}

func (r Required[T]) MarshalJSON() ([]byte, error) {
	if !r.sent {
		return []byte("null"), nil
	}
	encoded, err := json.Marshal(r.value)
	if err != nil {
		return nil, fmt.Errorf("write a number: %w", err)
	}
	return encoded, nil
}
