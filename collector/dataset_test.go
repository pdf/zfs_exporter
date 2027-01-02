package collector

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/pdf/zfs_exporter/v3/zfs/mock_zfs"
	"go.uber.org/mock/gomock"
)

type datasetResults struct {
	name    string
	results map[string]string
}

func TestDatsetMetrics(t *testing.T) {
	testCases := []struct {
		name           string
		kinds          []zfs.DatasetKind
		pools          []string
		explicitPools  []string
		propsRequested []string
		metricNames    []string
		propsResults   map[string][]datasetResults
		metricResults  string
	}{
		{
			name:           `all metrics`,
			kinds:          []zfs.DatasetKind{zfs.DatasetFilesystem},
			pools:          []string{`testpool`},
			propsRequested: []string{`available`, `compressratio`, `logicalused`, `logicalreferenced`, `quota`, `refcompressratio`, `referenced`, `refquota`, `refreservation`, `reservation`, `snapshot_count`, `snapshot_limit`, `used`, `usedbychildren`, `usedbydataset`, `usedbyrefreservation`, `usedbysnapshots`, `volsize`, `written`, `creation`, `keystatus`, `mountpoint`},
			metricNames:    []string{`zfs_dataset_available_bytes`, `zfs_dataset_compression_ratio`, `zfs_dataset_logical_used_bytes`, `zfs_dataset_logical_referenced_bytes`, `zfs_dataset_quota_bytes`, `zfs_dataset_referenced_compression_ratio`, `zfs_dataset_referenced_bytes`, `zfs_dataset_referenced_quota_bytes`, `zfs_dataset_reservation_bytes`, `zfs_dataset_snapshot_count_total`, `zfs_datset_snapshot_limit_total`, `zfs_dataset_used_bytes`, `zfs_dataset_used_by_children_bytes`, `zfs_dataset_used_by_datset_bytes`, `zfs_datset_used_by_referenced_reservation_bytes`, `zfs_dataset_used_by_snapshot_bytes`, `zfs_dataset_volume_size_bytes`, `zfs_dataset_written_bytes`},
			propsResults: map[string][]datasetResults{
				`testpool`: {
					{
						name: `testpool/test`,
						results: map[string]string{
							`available`:            `1024`,
							`compressratio`:        `2.50`,
							`logicalused`:          `1024`,
							`logicalreferenced`:    `512`,
							`quota`:                `512`,
							`refcompressratio`:     `24.00`,
							`referenced`:           `1024`,
							`refreservation`:       `1024`,
							`reservation`:          `1024`,
							`snapshot_count`:       `12`,
							`snapshot_limit`:       `24`,
							`used`:                 `1024`,
							`usedbychildren`:       `1024`,
							`usedbydataset`:        `1024`,
							`usedbyrefreservation`: `1024`,
							`usedbysnapshots`:      `1024`,
							`volsize`:              `1024`,
							`written`:              `1024`,
							`creation`:             `1756033110`,
							`keystatus`:            `available`,
							`mountpoint`:           `/testpool/test`,
						},
					},
				},
			},
			metricResults: `# HELP zfs_dataset_available_bytes The amount of space in bytes available to the dataset and all its children.
# TYPE zfs_dataset_available_bytes gauge
zfs_dataset_available_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_compression_ratio The ratio of compressed size vs uncompressed size for this dataset.
# TYPE zfs_dataset_compression_ratio gauge
zfs_dataset_compression_ratio{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 0.4
# HELP zfs_dataset_logical_used_bytes The amount of space in bytes that is "logically" consumed by this dataset and all its descendents. See the "used_bytes" property.
# TYPE zfs_dataset_logical_used_bytes gauge
zfs_dataset_logical_used_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_logical_referenced_bytes The amount of space that is "logically" accessible by this dataset. See the "referenced_bytes" property.
# TYPE zfs_dataset_logical_referenced_bytes gauge
zfs_dataset_logical_referenced_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 512
# HELP zfs_dataset_quota_bytes The maximum amount of space in bytes this dataset and its descendents can consume.
# TYPE zfs_dataset_quota_bytes gauge
zfs_dataset_quota_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 512
# HELP zfs_dataset_referenced_bytes The amount of data in bytes that is accessible by this dataset, which may or may not be shared with other datasets in the pool.
# TYPE zfs_dataset_referenced_bytes gauge
zfs_dataset_referenced_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_referenced_compression_ratio The ratio of compressed size vs uncompressed size for the referenced space of this dataset. See also the "compression_ratio" property.
# TYPE zfs_dataset_referenced_compression_ratio gauge
zfs_dataset_referenced_compression_ratio{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 0.041666666666666664
# HELP zfs_dataset_reservation_bytes The minimum amount of space in bytes guaranteed to a dataset and its descendants.
# TYPE zfs_dataset_reservation_bytes gauge
zfs_dataset_reservation_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_snapshot_count_total The total number of snapshots that exist under this location in the dataset tree. This value is only available when a snapshot_limit has been set somewhere in the tree under which the dataset resides.
# TYPE zfs_dataset_snapshot_count_total gauge
zfs_dataset_snapshot_count_total{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 12
# HELP zfs_dataset_used_by_children_bytes The amount of space in bytes used by children of this dataset, which would be freed if all the dataset's children were destroyed.
# TYPE zfs_dataset_used_by_children_bytes gauge
zfs_dataset_used_by_children_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_used_by_snapshot_bytes The amount of space in bytes consumed by snapshots of this dataset.
# TYPE zfs_dataset_used_by_snapshot_bytes gauge
zfs_dataset_used_by_snapshot_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_used_bytes The amount of space in bytes consumed by this dataset and all its descendents.
# TYPE zfs_dataset_used_bytes gauge
zfs_dataset_used_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_volume_size_bytes The logical size in bytes of this volume.
# TYPE zfs_dataset_volume_size_bytes gauge
zfs_dataset_volume_size_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_written_bytes The amount of referenced space in bytes written to this dataset since the previous snapshot.
# TYPE zfs_dataset_written_bytes gauge
zfs_dataset_written_bytes{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1024
# HELP zfs_dataset_creation_timestamp The unix timestamp when this dataset was created.
# TYPE zfs_dataset_creation_timestamp gauge
zfs_dataset_creation_timestamp{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1756033110
# HELP zfs_dataset_keystatus Indicates if the encryption key is currently loaded [0: none, 1: available, 2: unavailable]
# TYPE zfs_dataset_keystatus gauge
zfs_dataset_keystatus{mountpoint="/testpool/test",name="testpool/test",pool="testpool",type="filesystem"} 1
`,
		},
		{
			name:           `multiple pools`,
			kinds:          []zfs.DatasetKind{zfs.DatasetFilesystem},
			pools:          []string{`testpool1`, `testpool2`},
			propsRequested: []string{`available`},
			metricNames:    []string{`zfs_dataset_available_bytes`},
			propsResults: map[string][]datasetResults{
				`testpool1`: {
					{
						name: `testpool1/test`,
						results: map[string]string{
							`available`: `1024`,
						},
					},
				},
				`testpool2`: {
					{
						name: `testpool2/test`,
						results: map[string]string{
							`available`: `1024`,
						},
					},
				},
			},
			metricResults: `# HELP zfs_dataset_available_bytes The amount of space in bytes available to the dataset and all its children.
# TYPE zfs_dataset_available_bytes gauge
zfs_dataset_available_bytes{mountpoint="",name="testpool1/test",pool="testpool1",type="filesystem"} 1024
zfs_dataset_available_bytes{mountpoint="",name="testpool2/test",pool="testpool2",type="filesystem"} 1024
`,
		},
		{
			name:           `explicit pools`,
			kinds:          []zfs.DatasetKind{zfs.DatasetFilesystem},
			pools:          []string{`testpool1`, `testpool2`},
			explicitPools:  []string{`testpool1`},
			propsRequested: []string{`available`},
			metricNames:    []string{`zfs_dataset_available_bytes`},
			propsResults: map[string][]datasetResults{
				`testpool1`: {
					{
						name: `testpool1/test`,
						results: map[string]string{
							`available`: `1024`,
						},
					},
				},
				`testpool2`: {
					{
						name: `testpool2/test`,
						results: map[string]string{
							`available`: `1024`,
						},
					},
				},
			},
			metricResults: `# HELP zfs_dataset_available_bytes The amount of space in bytes available to the dataset and all its children.
# TYPE zfs_dataset_available_bytes gauge
zfs_dataset_available_bytes{mountpoint="",name="testpool1/test",pool="testpool1",type="filesystem"} 1024
`,
		},
		{
			name:           `unset values`,
			kinds:          []zfs.DatasetKind{zfs.DatasetSnapshot},
			pools:          []string{`testpool`},
			propsRequested: []string{`available`, `used`, `keystatus`},
			metricNames:    []string{`zfs_dataset_available_bytes`, `zfs_dataset_used_bytes`, `zfs_dataset_keystatus`},
			propsResults: map[string][]datasetResults{
				`testpool`: {
					{
						name: `testpool/test@snap`,
						results: map[string]string{
							`available`: `-`,
							`used`:      `1024`,
							`keystatus`: `-`,
						},
					},
				},
			},
			metricResults: `# HELP zfs_dataset_keystatus Indicates if the encryption key is currently loaded [0: none, 1: available, 2: unavailable].
# TYPE zfs_dataset_keystatus gauge
zfs_dataset_keystatus{mountpoint="",name="testpool/test@snap",pool="testpool",type="snapshot"} 0
# HELP zfs_dataset_used_bytes The amount of space in bytes consumed by this dataset and all its descendents.
# TYPE zfs_dataset_used_bytes gauge
zfs_dataset_used_bytes{mountpoint="",name="testpool/test@snap",pool="testpool",type="snapshot"} 1024
`,
		},
		{
			name:           `mountpoint label`,
			kinds:          []zfs.DatasetKind{zfs.DatasetFilesystem},
			pools:          []string{`testpool`},
			propsRequested: []string{`mountpoint`, `used`},
			metricNames:    []string{`zfs_dataset_used_bytes`},
			propsResults: map[string][]datasetResults{
				`testpool`: {
					{name: `testpool/a`, results: map[string]string{`mountpoint`: `/srv/with space`, `used`: `1`}},
					{name: `testpool/b`, results: map[string]string{`mountpoint`: `none`, `used`: `2`}},
					{name: `testpool/c`, results: map[string]string{`mountpoint`: `legacy`, `used`: `3`}},
					{name: `testpool/d`, results: map[string]string{`mountpoint`: `-`, `used`: `4`}},
				},
			},
			metricResults: `# HELP zfs_dataset_used_bytes The amount of space in bytes consumed by this dataset and all its descendents.
# TYPE zfs_dataset_used_bytes gauge
zfs_dataset_used_bytes{mountpoint="/srv/with space",name="testpool/a",pool="testpool",type="filesystem"} 1
zfs_dataset_used_bytes{mountpoint="none",name="testpool/b",pool="testpool",type="filesystem"} 2
zfs_dataset_used_bytes{mountpoint="legacy",name="testpool/c",pool="testpool",type="filesystem"} 3
zfs_dataset_used_bytes{mountpoint="",name="testpool/d",pool="testpool",type="filesystem"} 4
`,
		},
		{
			name:           `multiple collectors`,
			kinds:          []zfs.DatasetKind{zfs.DatasetFilesystem, zfs.DatasetSnapshot, zfs.DatasetVolume},
			pools:          []string{`testpool`},
			propsRequested: []string{`available`},
			metricNames:    []string{`zfs_dataset_available_bytes`},
			propsResults: map[string][]datasetResults{
				`testpool`: {
					{
						name: `testpool/test`,
						results: map[string]string{
							`available`: `1024`,
						},
					},
				},
			},
			metricResults: `# HELP zfs_dataset_available_bytes The amount of space in bytes available to the dataset and all its children.
# TYPE zfs_dataset_available_bytes gauge
zfs_dataset_available_bytes{mountpoint="",name="testpool/test",pool="testpool",type="filesystem"} 1024
zfs_dataset_available_bytes{mountpoint="",name="testpool/test",pool="testpool",type="snapshot"} 1024
zfs_dataset_available_bytes{mountpoint="",name="testpool/test",pool="testpool",type="volume"} 1024
`,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl, ctx := gomock.WithContext(context.Background(), t)
			zfsClient := mock_zfs.NewMockClient(ctrl)
			config := defaultConfig(zfsClient)
			if tc.explicitPools != nil {
				config.Pools = tc.explicitPools
			}

			zfsClient.EXPECT().PoolNames().Return(tc.pools, nil).Times(1)
			collector, err := NewZFS(config)
			if err != nil {
				t.Fatal(err)
			}
			collector.Collectors = make(map[string]State)

			for _, kind := range tc.kinds {
				switch kind {
				case zfs.DatasetFilesystem:
					collector.Collectors[`dataset-filesystem`] = State{
						Name:       "dataset-filesystem",
						Enabled:    boolPointer(true),
						Properties: stringPointer(strings.Join(tc.propsRequested, `,`)),
						factory:    newFilesystemCollector,
					}
				case zfs.DatasetSnapshot:
					collector.Collectors[`dataset-snapshot`] = State{
						Name:       "dataset-snapshot",
						Enabled:    boolPointer(true),
						Properties: stringPointer(strings.Join(tc.propsRequested, `,`)),
						factory:    newSnapshotCollector,
					}
				case zfs.DatasetVolume:
					collector.Collectors[`dataset-volume`] = State{
						Name:       "dataset-volume",
						Enabled:    boolPointer(true),
						Properties: stringPointer(strings.Join(tc.propsRequested, `,`)),
						factory:    newVolumeCollector,
					}
				}
				for _, pool := range tc.pools {
					if tc.explicitPools != nil {
						wanted := false
						for _, explicit := range tc.explicitPools {
							if pool == explicit {
								wanted = true
							}
							break
						}
						if !wanted {
							continue
						}
					}
					zfsDatasetResults := make([]*zfs.DatasetProperties, len(tc.propsResults[pool]))
					for i, propResults := range tc.propsResults[pool] {
						zfsDatasetResults[i] = decodeProperties[zfs.DatasetProperties](t, propResults.results)
						zfsDatasetResults[i].Name = propResults.name
					}
					zfsDatasets := mock_zfs.NewMockDatasets(ctrl)
					zfsDatasets.EXPECT().Properties(tc.propsRequested).Return(zfsDatasetResults, nil).Times(1)
					zfsClient.EXPECT().Datasets(pool, kind).Return(zfsDatasets).Times(1)
				}
			}

			if err = callCollector(ctx, collector, []byte(tc.metricResults), tc.metricNames); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestDatasetMountpointDefault checks which collectors select mountpoint by
// default.
func TestDatasetMountpointDefault(t *testing.T) {
	for props, want := range map[string]bool{
		defaultFilesystemProps: true,
		defaultSnapshotProps:   false,
		defaultVolumeProps:     false,
	} {
		if got := slices.Contains(splitProps(props), `mountpoint`); got != want {
			t.Errorf("mountpoint in %q = %v, want %v", props, got, want)
		}
	}
}

// TestDatasetLabelOnly checks that nothing is run when only a label is
// selected, since there is no metric to carry it.
func TestDatasetLabelOnly(t *testing.T) {
	// The mock fails the test on any call to the client.
	client := mock_zfs.NewMockClient(gomock.NewController(t))
	c, err := newFilesystemCollector(logger, client, []string{`mountpoint`})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.update(make(chan metric), []string{`testpool`}, nil); err != nil {
		t.Fatal(err)
	}
}

// TestDatasetCacheKey checks that a changed mountpoint keeps the metric's cache
// key, so the cache cannot report a dataset under both mountpoints.
func TestDatasetCacheKey(t *testing.T) {
	s, err := datasetMetrics.selected(`test`, mock_zfs.NewMockClient(gomock.NewController(t)), []string{`used`, `mountpoint`})
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan metric, 2)
	for _, mountpoint := range []string{`/old`, `/new`} {
		v := decodeProperties[zfs.DatasetProperties](t, map[string]string{`used`: `1`, `mountpoint`: mountpoint})
		s.fields.send(ch, v, `testpool/test`, `testpool`, `filesystem`)
	}
	if before, after := (<-ch).name, (<-ch).name; before != after {
		t.Errorf("cache key changed from %q to %q", before, after)
	}
}
