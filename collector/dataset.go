package collector

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	defaultFilesystemProps = `available,logicalused,quota,referenced,used,usedbydataset,written`
	defaultSnapshotProps   = `referenced,used,written`
	defaultVolumeProps     = `available,logicalused,referenced,used,usedbydataset,volsize,written`
)

var datasetMetrics = newMetricFields[zfs.DatasetProperties](subsystemDataset, `name`, `pool`, `type`)

func init() {
	registerCollector(`dataset-filesystem`, defaultEnabled, defaultFilesystemProps, newFilesystemCollector)
	registerCollector(`dataset-snapshot`, defaultDisabled, defaultSnapshotProps, newSnapshotCollector)
	registerCollector(`dataset-volume`, defaultEnabled, defaultVolumeProps, newVolumeCollector)
}

type datasetCollector struct {
	kind    zfs.DatasetKind
	client  zfs.Client
	props   []string
	metrics metricFields[zfs.DatasetProperties]
}

func (c *datasetCollector) describe(ch chan<- *prometheus.Desc) {
	c.metrics.describe(ch)
}

func (c *datasetCollector) update(ch chan<- metric, pools []string, excludes regexpCollection) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(pools))
	for _, pool := range pools {
		wg.Add(1)
		go func(pool string) {
			if err := c.updatePoolMetrics(ch, pool, excludes); err != nil {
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

func (c *datasetCollector) updatePoolMetrics(ch chan<- metric, pool string, excludes regexpCollection) error {
	datasets := c.client.Datasets(pool, c.kind)
	props, err := datasets.Properties(c.props...)
	if err != nil {
		return err
	}

	for _, dataset := range props {
		if excludes.MatchString(dataset.Name) {
			continue
		}
		c.metrics.send(ch, dataset, dataset.Name, pool, string(c.kind))
	}

	return nil
}

func newDatasetCollector(kind zfs.DatasetKind, _ *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	switch kind {
	case zfs.DatasetFilesystem, zfs.DatasetSnapshot, zfs.DatasetVolume:
	default:
		return nil, fmt.Errorf("unknown dataset type: %s", kind)
	}
	metrics, err := datasetMetrics.selected(`dataset-`+string(kind), props)
	if err != nil {
		return nil, err
	}

	return &datasetCollector{kind: kind, client: c, props: props, metrics: metrics}, nil
}

func newFilesystemCollector(l *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	return newDatasetCollector(zfs.DatasetFilesystem, l, c, props)
}

func newSnapshotCollector(l *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	return newDatasetCollector(zfs.DatasetSnapshot, l, c, props)
}

func newVolumeCollector(l *slog.Logger, c zfs.Client, props []string) (Collector, error) {
	return newDatasetCollector(zfs.DatasetVolume, l, c, props)
}
