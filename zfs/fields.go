package zfs

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// Struct tags on entity structs (PoolProperties, PoolStatus, DatasetProperties):
//
//	zfs_prop    The ZFS property name. If absent, a field with zfs_metric
//	            uses the name from its json tag.
//	zfs_metric  The metric name, without the namespace and subsystem, which
//	            the collector adds. Fields without it are not reported.
//	zfs_help    The metric's help text. A Legend from the field's type is
//	            appended in brackets.
//	zfs_kind    The metric type: "gauge" (the default) or "counter".
//
// A field with zfs_prop must have zfs_metric. A field with zfs_metric must
// have zfs_help, zfs_prop or a json tag, and a type whose pointer implements
// Value. A field that only JSON output provides must wrap that type in JSONOnly.

// ErrUnsupportedProperty is returned for a property that has no field.
var ErrUnsupportedProperty = errors.New(`unsupported property`)

// MetricKind is a metric's Prometheus value type.
type MetricKind int

const (
	Gauge MetricKind = iota
	Counter
)

// Field describes one tagged field of the properties struct T.
type Field[T any] struct {
	Prop     string // the ZFS property name
	Metric   string // zfs_metric
	Help     string // zfs_help, with the type's legend
	Kind     MetricKind
	JSONOnly bool // only available from JSON output
	index    int
}

// Value returns the field's value from v.
func (f Field[T]) Value(v *T) Value {
	return reflect.ValueOf(v).Elem().Field(f.index).Addr().Interface().(Value)
}

// Fields returns the fields of T that have zfs_metric, and checks that the
// tags are consistent with the field types.
func Fields[T any]() ([]Field[T], error) {
	t := reflect.TypeFor[T]()
	var fields []Field[T]
	for i := range t.NumField() {
		sf := t.Field(i)
		f := Field[T]{
			Prop:   propName(sf),
			Metric: sf.Tag.Get(`zfs_metric`),
			Help:   sf.Tag.Get(`zfs_help`),
			index:  i,
		}
		if f.Metric == `` {
			if sf.Tag.Get(`zfs_prop`) != `` {
				return nil, fmt.Errorf("%s.%s: zfs_prop needs zfs_metric", t.Name(), sf.Name)
			}
			continue
		}
		if f.Prop == `` {
			return nil, fmt.Errorf("%s.%s: zfs_metric needs a property name, from zfs_prop or json", t.Name(), sf.Name)
		}
		value := reflect.New(sf.Type).Interface()
		if j, ok := value.(jsonOnly); ok {
			f.JSONOnly = true
			value = j.unwrap()
		}
		if _, ok := value.(Value); !ok {
			return nil, fmt.Errorf("%s.%s: zfs_metric needs a type whose pointer implements Value", t.Name(), sf.Name)
		}
		if f.Help == `` {
			return nil, fmt.Errorf("%s.%s: zfs_metric needs zfs_help", t.Name(), sf.Name)
		}
		if l, ok := value.(Legend); ok {
			f.Help = fmt.Sprintf("%s [%s].", strings.TrimSuffix(f.Help, `.`), l.Legend())
		}
		switch kind := sf.Tag.Get(`zfs_kind`); kind {
		case ``, `gauge`:
			f.Kind = Gauge
		case `counter`:
			f.Kind = Counter
		default:
			return nil, fmt.Errorf("%s.%s: unknown zfs_kind %q", t.Name(), sf.Name, kind)
		}
		fields = append(fields, f)
	}
	return fields, nil
}

// propName returns a field's ZFS property name: zfs_prop, or the json name
// of a field with zfs_metric. It is empty for fields that have neither.
func propName(sf reflect.StructField) string {
	if name := sf.Tag.Get(`zfs_prop`); name != `` {
		return name
	}
	if sf.Tag.Get(`zfs_metric`) == `` {
		return ``
	}
	name, _, _ := strings.Cut(sf.Tag.Get(`json`), `,`)
	if name == `-` {
		return ``
	}
	return name
}

// propIndexes caches, for each entity struct, the field index of each
// property name, so setProperty does not scan the struct tags for every value.
var propIndexes sync.Map // reflect.Type -> map[string]int

func propIndex(t reflect.Type) map[string]int {
	if index, ok := propIndexes.Load(t); ok {
		return index.(map[string]int)
	}
	index := make(map[string]int, t.NumField())
	for i := range t.NumField() {
		if name := propName(t.Field(i)); name != `` {
			index[name] = i
		}
	}
	propIndexes.Store(t, index)
	return index
}

// setProperty sets the field for a property from each row of `-Hp` text
// output. JSON output decodes with encoding/json instead.
func setProperty[T any](dst *T, name, value string) error {
	v := reflect.ValueOf(dst).Elem()
	i, ok := propIndex(v.Type())[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnsupportedProperty, name)
	}
	if err := v.Field(i).Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(value)); err != nil {
		return fmt.Errorf("property %s: %w", name, err)
	}
	return nil
}
