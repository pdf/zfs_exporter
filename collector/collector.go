package collector

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"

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
	subsystemVdev    = `vdev`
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
	// skipped returns the selected properties that the client cannot provide.
	skipped() []string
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
// Fields with zfs_label are reported as labels on all of the metrics instead.
type metricFields[T any] struct {
	metrics []metricField[T]
	labels  []zfs.LabelField[T]
}

// newMetricFields builds the metrics for T, with the given labels followed by
// those from T's label fields. Every metric has all of the labels, whether or
// not their properties are selected, because Prometheus requires collectors
// that share a metric to agree on its labels. A tag mistake panics at startup;
// the zfs package's tests check every entity struct's tags first.
func newMetricFields[T any](subsystem string, labels ...string) metricFields[T] {
	fields, err := zfs.Fields[T]()
	if err != nil {
		panic(err)
	}
	labelFields, err := zfs.LabelFields[T]()
	if err != nil {
		panic(err)
	}
	m := metricFields[T]{labels: labelFields}
	labels = slices.Clone(labels)
	for _, f := range labelFields {
		labels = append(labels, f.Label)
	}
	for _, f := range fields {
		kind := prometheus.GaugeValue
		if f.Kind == zfs.Counter {
			kind = prometheus.CounterValue
		}
		name := prometheus.BuildFQName(namespace, subsystem, f.Metric)
		m.metrics = append(m.metrics, metricField[T]{field: f, name: name, desc: prometheus.NewDesc(name, f.Help, labels, nil), kind: kind})
	}
	return m
}

// props lists the properties that can be selected: metrics, then labels.
func (m metricFields[T]) props() []string {
	names := make([]string, 0, len(m.metrics)+len(m.labels))
	for _, f := range m.metrics {
		names = append(names, f.field.Prop)
	}
	for _, f := range m.labels {
		names = append(names, f.Prop)
	}
	return names
}

// selection is the properties selected for a collector that its client can
// provide, and their fields. Collectors embed it. Without any metrics there is
// nothing to report, even if props has properties that are labels.
type selection[T any] struct {
	props  []string
	fields metricFields[T]
	skip   []string
}

func (s selection[T]) describe(ch chan<- *prometheus.Desc) {
	s.fields.describe(ch)
}

func (s selection[T]) skipped() []string {
	return s.skip
}

// selected returns the selection for props, skipping those that need JSON
// output if c does not have it. It returns an error naming the collector's flag
// for the first property that is not supported.
func (m metricFields[T]) selected(collector string, c zfs.Client, props []string) (selection[T], error) {
	s := selection[T]{fields: metricFields[T]{labels: m.labels}}
	for _, p := range props {
		if slices.Contains(s.props, p) || slices.Contains(s.skip, p) {
			continue
		}
		label := slices.IndexFunc(m.labels, func(f zfs.LabelField[T]) bool { return f.Prop == p })
		metric := slices.IndexFunc(m.metrics, func(f metricField[T]) bool { return f.field.Prop == p })
		var jsonOnly bool
		switch {
		case label >= 0:
			jsonOnly = m.labels[label].JSONOnly
		case metric >= 0:
			jsonOnly = m.metrics[metric].field.JSONOnly
		default:
			return s, fmt.Errorf("--properties.%s: unsupported property %q, supported: %s", collector, p, strings.Join(m.props(), `,`))
		}
		if jsonOnly && !c.HasJSON() {
			s.skip = append(s.skip, p)
			continue
		}
		s.props = append(s.props, p)
		if metric >= 0 {
			s.fields.metrics = append(s.fields.metrics, m.metrics[metric])
		}
	}
	return s, nil
}

func (m metricFields[T]) describe(ch chan<- *prometheus.Desc) {
	for _, f := range m.metrics {
		ch <- f.desc
	}
}

// send reports each metric whose value is set in v. Values that ZFS reports
// as unset ("-" or "none") are not reported. labelValues identify the entity;
// the values of label fields are added from v.
func (m metricFields[T]) send(ch chan<- metric, v *T, labelValues ...string) {
	allValues := slices.Clone(labelValues)
	for _, f := range m.labels {
		allValues = append(allValues, f.Value(v))
	}
	for _, f := range m.metrics {
		x, ok := f.field.Value(v).Float64()
		if !ok {
			continue
		}
		ch <- metric{
			// The cache key leaves out label fields, so that a change to one
			// replaces the cached metric instead of adding a second series.
			name:       expandMetricName(f.name, labelValues...),
			prometheus: prometheus.MustNewConstMetric(f.desc, f.kind, x, allValues...),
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

// forEachPool calls f for all pools concurrently, and returns the first error
// after they have all returned.
func forEachPool(pools []string, f func(pool string) error) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(pools))
	for _, pool := range pools {
		wg.Add(1)
		go func(pool string) {
			if err := f(pool); err != nil {
				errChan <- err
			}
			wg.Done()
		}(pool)
	}
	wg.Wait()

	select {
	case err := <-errChan:
		return err
	default:
		return nil
	}
}
