package collector

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/kingpin/v2"
	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	defaultEnabled           = true
	defaultDisabled          = false
	namespace                = `zfs`
	helpDefaultStateEnabled  = `enabled`
	helpDefaultStateDisabled = `disabled`

	subsystemDataset = `dataset`
	subsystemPool    = `pool`
)

var (
	collectorStates        = make(map[string]State)
	scrapeDurationDescName = prometheus.BuildFQName(namespace, `scrape`, `collector_duration_seconds`)
	scrapeDurationDesc     = prometheus.NewDesc(
		scrapeDurationDescName,
		`zfs_exporter: Duration of a collector scrape.`,
		[]string{`collector`},
		nil,
	)
	scrapeSuccessDescName = prometheus.BuildFQName(namespace, `scrape`, `collector_success`)
	scrapeSuccessDesc     = prometheus.NewDesc(
		scrapeSuccessDescName,
		`zfs_exporter: Whether a collector succeeded.`,
		[]string{`collector`},
		nil,
	)
)

type factoryFunc func(l *slog.Logger, c zfs.Client, properties []string) (Collector, error)

// State holds metadata for managing collector status
type State struct {
	Name       string
	Enabled    *bool
	Properties *string
	factory    factoryFunc
}

// Collector defines the minimum functionality for registering a collector
type Collector interface {
	update(ch chan<- metric, pools []string, excludes regexpCollection) error
	describe(ch chan<- *prometheus.Desc)
}

type metric struct {
	name       string
	prometheus prometheus.Metric
}

// metricField is one reported field of an entity struct, with its
// descriptor.
type metricField[T any] struct {
	field zfs.Field[T]
	name  string
	desc  *prometheus.Desc
	kind  prometheus.ValueType
}

// metricFields are the reported fields of an entity struct (such as
// zfs.PoolProperties), built from its struct tags: the zfs_prop or json name
// selects a field, zfs_metric names its metric, and zfs_help describes it.
type metricFields[T any] []metricField[T]

// newMetricFields builds the metrics for T. A tag mistake panics at startup;
// the zfs package's tests check every entity struct's tags first.
func newMetricFields[T any](subsystem string, labels ...string) metricFields[T] {
	fields, err := zfs.Fields[T]()
	if err != nil {
		panic(err)
	}
	var m metricFields[T]
	for _, f := range fields {
		kind := prometheus.GaugeValue
		if f.Kind == zfs.Counter {
			kind = prometheus.CounterValue
		}
		name := prometheus.BuildFQName(namespace, subsystem, f.Metric)
		m = append(m, metricField[T]{field: f, name: name, desc: prometheus.NewDesc(name, f.Help, labels, nil), kind: kind})
	}
	return m
}

// props lists the properties that can be selected, in field order.
func (m metricFields[T]) props() []string {
	names := make([]string, len(m))
	for i, f := range m {
		names[i] = f.field.Prop
	}
	return names
}

// selected returns the metrics for props, or an error naming the collector's
// flag for the first property that is not supported.
func (m metricFields[T]) selected(collector string, props []string) (metricFields[T], error) {
	supported := m.props()
	for _, p := range props {
		if !slices.Contains(supported, p) {
			return nil, fmt.Errorf("--properties.%s: unsupported property %q, supported: %s", collector, p, strings.Join(supported, `,`))
		}
	}
	var out metricFields[T]
	for _, f := range m {
		if slices.Contains(props, f.field.Prop) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m metricFields[T]) describe(ch chan<- *prometheus.Desc) {
	for _, f := range m {
		ch <- f.desc
	}
}

// send reports each metric whose value is set in v. Values that ZFS reports
// as unset ("-" or "none") are not reported.
func (m metricFields[T]) send(ch chan<- metric, v *T, labelValues ...string) {
	for _, f := range m {
		x, ok := f.field.Value(v).Float64()
		if !ok {
			continue
		}
		ch <- metric{
			name:       expandMetricName(f.name, labelValues...),
			prometheus: prometheus.MustNewConstMetric(f.desc, f.kind, x, labelValues...),
		}
	}
}

func registerCollector(collector string, isDefaultEnabled bool, defaultProps string, factory factoryFunc) {
	helpDefaultState := helpDefaultStateDisabled
	if isDefaultEnabled {
		helpDefaultState = helpDefaultStateEnabled
	}

	enabledFlagName := fmt.Sprintf("collector.%s", collector)
	enabledFlagHelp := fmt.Sprintf("Enable the %s collector (default: %s)", collector, helpDefaultState)
	enabledDefaultValue := strconv.FormatBool(isDefaultEnabled)

	propsFlagName := fmt.Sprintf("properties.%s", collector)
	propsFlagHelp := fmt.Sprintf("Properties to include for the %s collector, comma-separated.", collector)

	enabledFlag := kingpin.Flag(enabledFlagName, enabledFlagHelp).Default(enabledDefaultValue).Bool()
	propsFlag := kingpin.Flag(propsFlagName, propsFlagHelp).Default(defaultProps).String()

	collectorStates[collector] = State{
		Enabled:    enabledFlag,
		Properties: propsFlag,
		factory:    factory,
	}
}

func expandMetricName(prefix string, context ...string) string {
	return strings.Join(append(context, prefix), `-`)
}

// splitProps splits a --properties.* value, ignoring empty names.
func splitProps(props string) []string {
	var out []string
	for _, p := range strings.Split(props, `,`) {
		if p = strings.TrimSpace(p); p != `` {
			out = append(out, p)
		}
	}
	return out
}
