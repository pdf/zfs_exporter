package zfs

import (
	"encoding/json"
	"errors"
)

// ErrRequiresJSON is returned for a property that text output does not have.
var ErrRequiresJSON = errors.New(`property needs JSON output, from OpenZFS 2.3 or later`)

// JSONOnly is a T that is only available from JSON output. Use it as the type of
// a field that the text client cannot provide.
type JSONOnly[T any] struct {
	Value T
}

func (j *JSONOnly[T]) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &j.Value) }

// UnmarshalText always fails, since it is only used for text output.
func (j *JSONOnly[T]) UnmarshalText([]byte) error { return ErrRequiresJSON }

func (j *JSONOnly[T]) Float64() (float64, bool) { return j.unwrap().(Value).Float64() }

func (j *JSONOnly[T]) Label() string { return j.unwrap().(LabelValue).Label() }

func (j *JSONOnly[T]) unwrap() any { return &j.Value }

// jsonOnly is implemented by every JSONOnly[T].
type jsonOnly interface {
	unwrap() any
}
