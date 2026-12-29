package collector

import (
	"log/slog"

	"github.com/pdf/zfs_exporter/v3/zfs"
)

const (
	defaultPoolStatusProps      = `error_count`
	defaultPoolStatusScanProps  = `state,start_time,end_time,to_examine,examined,issued,processed,errors`
	defaultPoolStatusVdevProps  = `state,read_errors,write_errors,checksum_errors,slow_ios`
	defaultPoolStatusSpareProps = `state`
)

var (
	poolStatusMetrics      = newMetricFields[zfs.PoolStatus](subsystemPool, `pool`)
	poolStatusScanMetrics  = newMetricFields[zfs.ScanStatus](subsystemPool, `pool`, `function`)
	poolStatusVdevMetrics  = newMetricFields[zfs.VdevStatus](subsystemVdev, `pool`, `vdev`, `type`, `class`)
	poolStatusSpareMetrics = newMetricFields[zfs.SpareStatus](subsystemVdev, `pool`, `vdev`)
)

func init() {
	registerCollector(`pool-status`, defaultEnabled, defaultPoolStatusProps, newPoolStatusCollector)
	registerCollector(`pool-status-scan`, defaultEnabled, defaultPoolStatusScanProps, newPoolStatusScanCollector)
	registerCollector(`pool-status-vdev`, defaultEnabled, defaultPoolStatusVdevProps, newPoolStatusVdevCollector)
	registerCollector(`pool-status-spare`, defaultEnabled, defaultPoolStatusSpareProps, newPoolStatusSpareCollector)
}

// forEachPoolStatus calls f with the status of each pool, concurrently.
func forEachPoolStatus(client zfs.Client, pools []string, f func(pool string, status *zfs.PoolStatus)) error {
	return forEachPool(pools, func(pool string) error {
		status, err := client.Pool(pool).Status()
		if err != nil {
			return err
		}
		f(pool, status)
		return nil
	})
}

type poolStatusCollector struct {
	selection[zfs.PoolStatus]
	client zfs.Client
}

func (c *poolStatusCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPoolStatus(c.client, pools, func(pool string, status *zfs.PoolStatus) {
		c.metrics.send(ch, status, pool)
	})
}

func newPoolStatusCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolStatusMetrics.selected(`pool-status`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolStatusCollector{selection: selection, client: c}, nil
}

type poolStatusScanCollector struct {
	selection[zfs.ScanStatus]
	client zfs.Client
}

func (c *poolStatusScanCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPoolStatus(c.client, pools, func(pool string, status *zfs.PoolStatus) {
		if status.Scan != nil {
			c.metrics.send(ch, status.Scan, pool, status.Scan.Function)
		}
	})
}

func newPoolStatusScanCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolStatusScanMetrics.selected(`pool-status-scan`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolStatusScanCollector{selection: selection, client: c}, nil
}

type poolStatusVdevCollector struct {
	selection[zfs.VdevStatus]
	client zfs.Client
}

func (c *poolStatusVdevCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPoolStatus(c.client, pools, func(pool string, status *zfs.PoolStatus) {
		for _, vdev := range status.AllVdevs() {
			c.metrics.send(ch, vdev, pool, vdev.Name, vdev.Type, vdev.Class)
		}
	})
}

func newPoolStatusVdevCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolStatusVdevMetrics.selected(`pool-status-vdev`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolStatusVdevCollector{selection: selection, client: c}, nil
}

type poolStatusSpareCollector struct {
	selection[zfs.SpareStatus]
	client zfs.Client
}

func (c *poolStatusSpareCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPoolStatus(c.client, pools, func(pool string, status *zfs.PoolStatus) {
		for _, spare := range status.AllSpares() {
			c.metrics.send(ch, spare, pool, spare.Name)
		}
	})
}

func newPoolStatusSpareCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolStatusSpareMetrics.selected(`pool-status-spare`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolStatusSpareCollector{selection: selection, client: c}, nil
}
