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
//	            or zfs_label uses the name from its json tag.
//	zfs_metric  The metric name, without the namespace and subsystem, which
//	            the collector adds.
//	zfs_label   The name of a label that the property's value is reported
//	            as, on all of the entity's metrics.
//	zfs_help    The metric's help text. A Legend from the field's type is
//	            appended in brackets.
//	zfs_kind    The metric type: "gauge" (the default) or "counter".
//
// Fields with neither zfs_metric nor zfs_label are not reported, and no field
// can have both. A field with zfs_prop must have one of them, and a field with
// either must have zfs_prop or a json tag. A field with zfs_metric must have
// zfs_help, and a type whose pointer implements Value. A field with zfs_label
// must have a type whose pointer implements LabelValue. A field that only JSON
// output provides must wrap that type in JSONOnly.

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

// LabelField describes one field of the properties struct T that is reported
// as a label.
type LabelField[T any] struct {
	Prop     string // the ZFS property name
	Label    string // zfs_label
	JSONOnly bool   // only available from JSON output
	index    int
}

// Value returns the field's label value from v.
func (f LabelField[T]) Value(v *T) string {
	return reflect.ValueOf(v).Elem().Field(f.index).Addr().Interface().(LabelValue).Label()
}

// LabelFields returns the fields of T that have zfs_label, and checks that the
// tags are consistent with the field types.
func LabelFields[T any]() ([]LabelField[T], error) {
	t := reflect.TypeFor[T]()
	var fields []LabelField[T]
	for i := range t.NumField() {
		sf := t.Field(i)
		f := LabelField[T]{Prop: propName(sf), Label: sf.Tag.Get(`zfs_label`), index: i}
		if f.Label == `` {
			continue
		}
		if sf.Tag.Get(`zfs_metric`) != `` {
			return nil, fmt.Errorf("%s.%s: zfs_label cannot be combined with zfs_metric", t.Name(), sf.Name)
		}
		if f.Prop == `` {
			return nil, fmt.Errorf("%s.%s: zfs_label needs a property name, from zfs_prop or json", t.Name(), sf.Name)
		}
		value := reflect.New(sf.Type).Interface()
		if j, ok := value.(jsonOnly); ok {
			f.JSONOnly = true
			value = j.unwrap()
		}
		if _, ok := value.(LabelValue); !ok {
			return nil, fmt.Errorf("%s.%s: zfs_label needs a type whose pointer implements LabelValue", t.Name(), sf.Name)
		}
		fields = append(fields, f)
	}
	return fields, nil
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
			if sf.Tag.Get(`zfs_prop`) != `` && sf.Tag.Get(`zfs_label`) == `` {
				return nil, fmt.Errorf("%s.%s: zfs_prop needs zfs_metric or zfs_label", t.Name(), sf.Name)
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
// of a field with zfs_metric or zfs_label. It is empty for other fields.
func propName(sf reflect.StructField) string {
	if name := sf.Tag.Get(`zfs_prop`); name != `` {
		return name
	}
	if sf.Tag.Get(`zfs_metric`) == `` && sf.Tag.Get(`zfs_label`) == `` {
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
