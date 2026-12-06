package collector

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/pdf/zfs_exporter/v2/zfs"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	defaultPoolStatusProps = `error_count,` +
		`scan.state,scan.start_time,scan.end_time,scan.to_examine,scan.examined,scan.issued,scan.processed,scan.errors,` +
		`vdev.state,vdev.read_errors,vdev.write_errors,vdev.checksum_errors,vdev.slow_ios,` +
		`spare.state`

	// Groups of pool-status properties, written as <group>.<field>. Pool fields have no group.
	poolStatusGroupPool  = ``
	poolStatusGroupScan  = `scan`
	poolStatusGroupVdev  = `vdev`
	poolStatusGroupSpare = `spare`
)

var (
	vdevStateHelp = fmt.Sprintf("[%d: %s, %d: %s, %d: %s, %d: %s, %d: %s, %d: %s, %d: %s, %d: %s, %d: %s]",
		poolOnline, zfs.PoolOnline,
		poolDegraded, zfs.PoolDegraded,
		poolFaulted, zfs.PoolFaulted,
		poolOffline, zfs.PoolOffline,
		poolUnavail, zfs.PoolUnavail,
		poolRemoved, zfs.PoolRemoved,
		poolSuspended, zfs.PoolSuspended,
		vdevAvail, zfs.VdevAvail,
		vdevInUse, zfs.VdevInUse,
	)

	scanLabels               = []string{`pool`, `function`}
	vdevLabels               = []string{`pool`, `vdev`, `type`, `class`}
	spareLabels              = []string{`pool`, `vdev`}
	poolStatusPoolProperties = propertyStore{
		defaultSubsystem: subsystemPool,
		defaultLabels:    poolLabels,
		store: map[string]property{
			`error_count`: newProperty(
				subsystemPool,
				`data_errors`,
				`Number of data errors in the pool, as listed by zpool status -v.`,
				transformNumeric,
				prometheus.GaugeValue,
				poolLabels...,
			),
		},
	}
	poolStatusScanProperties = propertyStore{
		defaultSubsystem: subsystemPool,
		defaultLabels:    scanLabels,
		store: map[string]property{
			`state`: newProperty(
				subsystemPool,
				`scan_state`,
				fmt.Sprintf("State of the most recent scrub or resilver [%d: %s, %d: %s, %d: %s, %d: %s, %d: %s].",
					scanNone, zfs.ScanNone,
					scanScanning, zfs.ScanScanning,
					scanFinished, zfs.ScanFinished,
					scanCanceled, zfs.ScanCanceled,
					scanErrorScrubbing, zfs.ScanErrorScrubbing,
				),
				transformScanState,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`start_time`: newProperty(
				subsystemPool,
				`scan_start_time_seconds`,
				`Time the most recent scrub or resilver started, in seconds since the epoch.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`end_time`: newProperty(
				subsystemPool,
				`scan_end_time_seconds`,
				`Time the most recent scrub or resilver ended, in seconds since the epoch, or 0 while it is running.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`to_examine`: newProperty(
				subsystemPool,
				`scan_to_examine_bytes`,
				`Bytes the most recent scrub or resilver has to examine.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`examined`: newProperty(
				subsystemPool,
				`scan_examined_bytes`,
				`Bytes the most recent scrub or resilver has examined.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`issued`: newProperty(
				subsystemPool,
				`scan_issued_bytes`,
				`Bytes the most recent scrub or resilver has issued, its progress is the ratio of issued to examine.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`processed`: newProperty(
				subsystemPool,
				`scan_processed_bytes`,
				`Bytes repaired by the most recent scrub, or resilvered by the most recent resilver.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
			`errors`: newProperty(
				subsystemPool,
				`scan_errors`,
				`Number of errors found by the most recent scrub or resilver.`,
				transformNumeric,
				prometheus.GaugeValue,
				scanLabels...,
			),
		},
	}
	poolStatusVdevProperties = propertyStore{
		defaultSubsystem: subsystemVdev,
		defaultLabels:    vdevLabels,
		store: map[string]property{
			`state`: newProperty(
				subsystemVdev,
				`state`,
				`State of the vdev `+vdevStateHelp+`.`,
				transformVdevState,
				prometheus.GaugeValue,
				vdevLabels...,
			),
			`read_errors`: newProperty(
				subsystemVdev,
				`read_errors_total`,
				`Number of read errors on the vdev, reset by zpool clear and when the pool is imported.`,
				transformNumeric,
				prometheus.CounterValue,
				vdevLabels...,
			),
			`write_errors`: newProperty(
				subsystemVdev,
				`write_errors_total`,
				`Number of write errors on the vdev, reset by zpool clear and when the pool is imported.`,
				transformNumeric,
				prometheus.CounterValue,
				vdevLabels...,
			),
			`checksum_errors`: newProperty(
				subsystemVdev,
				`checksum_errors_total`,
				`Number of checksum errors on the vdev, reset by zpool clear and when the pool is imported.`,
				transformNumeric,
				prometheus.CounterValue,
				vdevLabels...,
			),
			`slow_ios`: newProperty(
				subsystemVdev,
				`slow_ios_total`,
				`Number of slow I/Os on the leaf vdev, reset by zpool clear and when the pool is imported.`,
				transformNumeric,
				prometheus.CounterValue,
				vdevLabels...,
			),
		},
	}
	poolStatusSpareProperties = propertyStore{
		defaultSubsystem: subsystemVdev,
		defaultLabels:    spareLabels,
		store: map[string]property{
			`state`: newProperty(
				subsystemVdev,
				`spare_state`,
				`State of the spare in the pool's spares list `+vdevStateHelp+`.`,
				transformVdevState,
				prometheus.GaugeValue,
				spareLabels...,
			),
		},
	}

	poolStatusStores = map[string]*propertyStore{
		poolStatusGroupPool:  &poolStatusPoolProperties,
		poolStatusGroupScan:  &poolStatusScanProperties,
		poolStatusGroupVdev:  &poolStatusVdevProperties,
		poolStatusGroupSpare: &poolStatusSpareProperties,
	}
)

func init() {
	registerCollector(`pool-status`, defaultDisabled, defaultPoolStatusProps, newPoolStatusCollector)
}

type poolStatusCollector struct {
	log    *slog.Logger
	client zfs.Client
	// props holds the requested fields of each group.
	props map[string][]string
}

func (c *poolStatusCollector) describe(ch chan<- *prometheus.Desc) {
	for group, fields := range c.props {
		for _, field := range fields {
			prop, err := poolStatusStores[group].find(field)
			if err != nil {
				c.log.Warn(propertyUnsupportedMsg, `help`, helpIssue, `collector`, `pool-status`, `property`, joinPoolStatusProperty(group, field), `err`, err)
				continue
			}
			ch <- prop.desc
		}
	}
}

func (c *poolStatusCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(pools))
	for _, pool := range pools {
		wg.Go(func() {
			if err := c.updatePoolStatusMetrics(ch, pool); err != nil {
				errChan <- err
			}
		})
	}
	wg.Wait()

	select {
	case err := <-errChan:
		return err
	default:
		return nil
	}
}

func (c *poolStatusCollector) updatePoolStatusMetrics(ch chan<- metric, pool string) error {
	status, err := c.client.Pool(pool).Status()
	if err != nil {
		return err
	}

	if err = c.push(ch, poolStatusGroupPool, status.Properties(), pool); err != nil {
		return err
	}
	// A pool that has never been scrubbed or resilvered reports no scan.
	if scan := status.ScanProperties(); len(scan) > 0 {
		if err = c.push(ch, poolStatusGroupScan, scan, pool, scan[`function`]); err != nil {
			return err
		}
	}
	for _, vdev := range status.Vdevs() {
		props := vdev.Properties()
		if err = c.push(ch, poolStatusGroupVdev, props, pool, vdev.VdevName(), props[`vdev_type`], props[`class`]); err != nil {
			return err
		}
	}
	for _, spare := range status.Spares() {
		if err = c.push(ch, poolStatusGroupSpare, spare.Properties(), pool, spare.VdevName()); err != nil {
			return err
		}
	}

	return nil
}

// push sends the requested fields of group that are present in values. Fields are omitted where they do not apply,
// such as slow_ios on vdevs that are not leaves.
func (c *poolStatusCollector) push(ch chan<- metric, group string, values map[string]string, labelValues ...string) error {
	for _, field := range c.props[group] {
		value, ok := values[field]
		if !ok {
			continue
		}
		prop, err := poolStatusStores[group].find(field)
		if err != nil {
			c.log.Warn(propertyUnsupportedMsg, `help`, helpIssue, `collector`, `pool-status`, `property`, joinPoolStatusProperty(group, field), `err`, err)
		}
		if err = prop.push(ch, value, labelValues...); err != nil {
			return err
		}
	}

	return nil
}

func joinPoolStatusProperty(group, field string) string {
	if group == poolStatusGroupPool {
		return field
	}

	return group + `.` + field
}

func newPoolStatusCollector(l *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	groups := make(map[string][]string)
	for _, p := range props {
		if p == `` {
			continue
		}
		group, field, found := strings.Cut(p, `.`)
		if !found {
			group, field = poolStatusGroupPool, p
		}
		if _, ok := poolStatusStores[group]; !ok {
			return nil, fmt.Errorf("unknown pool-status property group %q in %q", group, p)
		}
		groups[group] = append(groups[group], field)
	}

	return &poolStatusCollector{log: l, client: c, props: groups}, nil
}
