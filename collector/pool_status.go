package collector

import (
	"log/slog"

	"github.com/pdf/zfs_exporter/v3/zfs"
)

const (
	defaultPoolStatusProps = `error_count`
)

var poolStatusMetrics = newMetricFields[zfs.PoolStatus](subsystemPool, `pool`)

func init() {
	registerCollector(`pool-status`, defaultEnabled, defaultPoolStatusProps, newPoolStatusCollector)
}

type poolStatusCollector struct {
	selection[zfs.PoolStatus]
	client zfs.Client
}

func (c *poolStatusCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPool(pools, func(pool string) error {
		status, err := c.client.Pool(pool).Status()
		if err != nil {
			return err
		}
		c.metrics.send(ch, status, pool)
		return nil
	})
}

func newPoolStatusCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolStatusMetrics.selected(`pool-status`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolStatusCollector{selection: selection, client: c}, nil
}
