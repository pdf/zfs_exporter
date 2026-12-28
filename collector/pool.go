package collector

import (
	"log/slog"
	"sync"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	defaultPoolProps = `allocated,dedupratio,fragmentation,free,freeing,health,leaked,readonly,size`
)

var poolMetrics = newMetricFields[zfs.PoolProperties](subsystemPool, `pool`)

func init() {
	registerCollector(`pool`, defaultEnabled, defaultPoolProps, newPoolCollector)
}

type poolCollector struct {
	client  zfs.Client
	props   []string
	metrics metricFields[zfs.PoolProperties]
}

func (c *poolCollector) describe(ch chan<- *prometheus.Desc) {
	c.metrics.describe(ch)
}

func (c *poolCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(pools))
	for _, pool := range pools {
		wg.Add(1)
		go func(pool string) {
			if err := c.updatePoolMetrics(ch, pool); err != nil {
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
	metrics, err := poolMetrics.selected(`pool`, props)
	if err != nil {
		return nil, err
	}
	return &poolCollector{client: c, props: props, metrics: metrics}, nil
}
