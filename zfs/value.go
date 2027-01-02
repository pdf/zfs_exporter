package zfs

import (
	"encoding"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Value is a property value that can be reported as a metric. Float64 returns
// ok false when the property is unset or was not requested.
type Value interface {
	encoding.TextUnmarshaler
	Float64() (v float64, ok bool)
}

// LabelValue is a property value that can be reported as a metric label. Label
// returns an empty string when the property is unset or was not requested,
// which Prometheus treats as the label being absent.
type LabelValue interface {
	encoding.TextUnmarshaler
	Label() string
}

// Legend describes a value type's codes for the metric's help text.
type Legend interface {
	Legend() string
}

// isUnset reports whether b is a value that ZFS prints for an unset property.
func isUnset(b []byte) bool {
	return string(b) == "-" || string(b) == "none"
}

// unmarshalValue decodes a JSON property object ({"value": "..."}) or a bare
// string into dst.
func unmarshalValue(b []byte, dst encoding.TextUnmarshaler) error {
	var value string
	if len(b) > 0 && b[0] == '{' {
		var p struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return err
		}
		value = p.Value
	} else if err := json.Unmarshal(b, &value); err != nil {
		return err
	}
	return dst.UnmarshalText([]byte(value))
}

// Uint64 is a size in bytes, a count, or a timestamp.
type Uint64 struct {
	Value uint64
	Set   bool
}

func (u *Uint64) UnmarshalJSON(b []byte) error { return unmarshalValue(b, u) }

func (u *Uint64) UnmarshalText(b []byte) error {
	*u = Uint64{}
	if isUnset(b) {
		return nil
	}
	v, err := strconv.ParseUint(string(b), 10, 64)
	if err != nil {
		return fmt.Errorf("numeric property: %w", err)
	}
	*u = Uint64{Value: v, Set: true}
	return nil
}

func (u Uint64) Float64() (float64, bool) { return float64(u.Value), u.Set }

// Percent is a percentage ("63"), reported as a ratio (0.63).
type Percent struct {
	Value float64
	Set   bool
}

func (p *Percent) UnmarshalJSON(b []byte) error { return unmarshalValue(b, p) }

func (p *Percent) UnmarshalText(b []byte) error {
	*p = Percent{}
	if isUnset(b) {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(string(b), "%"), 64)
	if err != nil {
		return fmt.Errorf("percentage property: %w", err)
	}
	*p = Percent{Value: v, Set: true}
	return nil
}

func (p Percent) Float64() (float64, bool) { return p.Value / 100, p.Set }

// Multiplier is a multiplier ("1.25"), reported as its inverse (0.8).
type Multiplier struct {
	Value float64
	Set   bool
}

func (m *Multiplier) UnmarshalJSON(b []byte) error { return unmarshalValue(b, m) }

func (m *Multiplier) UnmarshalText(b []byte) error {
	*m = Multiplier{}
	if isUnset(b) {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(string(b), "x"), 64)
	if err != nil {
		return fmt.Errorf("multiplier property: %w", err)
	}
	*m = Multiplier{Value: v, Set: true}
	return nil
}

func (m Multiplier) Float64() (float64, bool) { return 1 / m.Value, m.Set }

// Bool is an on/off property, reported as 1 or 0.
type Bool struct {
	Value bool
	Set   bool
}

func (o *Bool) UnmarshalJSON(b []byte) error { return unmarshalValue(b, o) }

func (o *Bool) UnmarshalText(b []byte) error {
	switch string(b) {
	case `on`, `yes`, `enabled`, `active`:
		*o = Bool{Value: true, Set: true}
	case `off`, `no`, `disabled`, `inactive`:
		*o = Bool{Value: false, Set: true}
	case `-`:
		*o = Bool{}
	default:
		return fmt.Errorf("could not convert %q to bool", b)
	}
	return nil
}

func (o Bool) Float64() (float64, bool) {
	if o.Value {
		return 1, o.Set
	}
	return 0, o.Set
}

// String is a text property, reported as a label. Only "-" is unset: "none" is
// kept, since it is a setting for properties such as mountpoint.
type String struct {
	Value string
	Set   bool
}

func (s *String) UnmarshalJSON(b []byte) error { return unmarshalValue(b, s) }

// UnmarshalText replaces invalid UTF-8, which paths may contain but label
// values may not.
func (s *String) UnmarshalText(b []byte) error {
	*s = String{}
	if string(b) == "-" {
		return nil
	}
	*s = String{Value: strings.ToValidUTF8(string(b), "\uFFFD"), Set: true}
	return nil
}

func (s String) Label() string { return s.Value }

// enum returns a value's code: its index in states.
func enum[S ~string](states []S, value S) (float64, bool) {
	for code, s := range states {
		if s == value {
			return float64(code), true
		}
	}
	return 0, false
}

// legend lists the codes of states, such as "0: ONLINE, 1: DEGRADED, ...".
func legend[S ~string](states []S) string {
	codes := make([]string, len(states))
	for code, s := range states {
		codes[code] = fmt.Sprintf("%d: %s", code, s)
	}
	return strings.Join(codes, ", ")
}
