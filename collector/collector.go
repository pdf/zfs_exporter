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

// selection is the properties selected for a collector that its client can
// provide, and their metrics. Collectors embed it.
type selection[T any] struct {
	props   []string
	metrics metricFields[T]
	skip    []string
}

func (s selection[T]) describe(ch chan<- *prometheus.Desc) {
	s.metrics.describe(ch)
}

func (s selection[T]) skipped() []string {
	return s.skip
}

// selected returns the selection for props, skipping those that need JSON
// output if c does not have it. It returns an error naming the collector's flag
// for the first property that is not supported.
func (m metricFields[T]) selected(collector string, c zfs.Client, props []string) (selection[T], error) {
	var s selection[T]
	for _, p := range props {
		i := slices.IndexFunc(m, func(f metricField[T]) bool { return f.field.Prop == p })
		if i < 0 {
			return s, fmt.Errorf("--properties.%s: unsupported property %q, supported: %s", collector, p, strings.Join(m.props(), `,`))
		}
		if slices.Contains(s.props, p) || slices.Contains(s.skip, p) {
			continue
		}
		if m[i].field.JSONOnly && !c.HasJSON() {
			s.skip = append(s.skip, p)
			continue
		}
		s.props = append(s.props, p)
		s.metrics = append(s.metrics, m[i])
	}
	return s, nil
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
