package collector

import (
	"log/slog"

	"github.com/pdf/zfs_exporter/v3/zfs"
)

const (
	defaultPoolProps = `allocated,dedupratio,fragmentation,free,freeing,health,leaked,readonly,size`
)

var poolMetrics = newMetricFields[zfs.PoolProperties](subsystemPool, `pool`)

func init() {
	registerCollector(`pool`, defaultEnabled, defaultPoolProps, newPoolCollector)
}

type poolCollector struct {
	selection[zfs.PoolProperties]
	client zfs.Client
}

func (c *poolCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	if len(c.props) == 0 {
		return nil
	}

	return forEachPool(pools, func(pool string) error {
		return c.updatePoolMetrics(ch, pool)
	})
}

func (c *poolCollector) updatePoolMetrics(ch chan<- metric, pool string) error {
	p := c.client.Pool(pool)
	props, err := p.Properties(c.props...)
	if err != nil {
		return err
	}

	c.metrics.send(ch, props, pool)
	return nil
}

func newPoolCollector(_ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	selection, err := poolMetrics.selected(`pool`, c, props)
	if err != nil {
		return nil, err
	}
	return &poolCollector{selection: selection, client: c}, nil
}
