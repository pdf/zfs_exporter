package collector

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pdf/zfs_exporter/v2/zfs"
	"github.com/pdf/zfs_exporter/v2/zfs/mock_zfs"
	"go.uber.org/mock/gomock"
)

type testVdev struct {
	name  string
	props map[string]string
}

type testPoolStatus struct {
	props  map[string]string
	scan   map[string]string
	vdevs  []testVdev
	spares []testVdev
}

func TestPoolStatusMetrics(t *testing.T) {
	testCases := []struct {
		name           string
		pools          []string
		propsRequested []string
		metricNames    []string
		statusResults  map[string]testPoolStatus
		metricResults  string
	}{
		{
			name:           `all metrics`,
			pools:          []string{`testpool`},
			propsRequested: strings.Split(defaultPoolStatusProps, `,`),
			metricNames: []string{
				`zfs_pool_data_errors`,
				`zfs_pool_scan_state`, `zfs_pool_scan_start_time_seconds`, `zfs_pool_scan_end_time_seconds`, `zfs_pool_scan_to_examine_bytes`,
				`zfs_pool_scan_examined_bytes`, `zfs_pool_scan_issued_bytes`, `zfs_pool_scan_processed_bytes`, `zfs_pool_scan_errors`,
				`zfs_vdev_state`, `zfs_vdev_read_errors_total`, `zfs_vdev_write_errors_total`, `zfs_vdev_checksum_errors_total`, `zfs_vdev_slow_ios_total`,
				`zfs_vdev_spare_state`,
			},
			statusResults: map[string]testPoolStatus{
				`testpool`: {
					props: map[string]string{`name`: `testpool`, `state`: `ONLINE`, `error_count`: `2`},
					scan: map[string]string{
						`function`:   `SCRUB`,
						`state`:      `FINISHED`,
						`start_time`: `1796510178`,
						`end_time`:   `1796570622`,
						`to_examine`: `4096`,
						`examined`:   `4096`,
						`issued`:     `4096`,
						`processed`:  `512`,
						`errors`:     `1`,
					},
					vdevs: []testVdev{
						{`testpool`, map[string]string{`vdev_type`: `root`, `class`: `normal`, `state`: `DEGRADED`, `read_errors`: `0`, `write_errors`: `0`, `checksum_errors`: `0`}},
						{`spare-0`, map[string]string{`vdev_type`: `spare`, `class`: `normal`, `state`: `DEGRADED`, `read_errors`: `0`, `write_errors`: `0`, `checksum_errors`: `0`}},
						{`sda1`, map[string]string{`vdev_type`: `disk`, `class`: `normal`, `state`: `FAULTED`, `read_errors`: `8`, `write_errors`: `1`, `checksum_errors`: `3`, `slow_ios`: `2`}},
						{`sdz1`, map[string]string{`vdev_type`: `disk`, `class`: `spare`, `state`: `ONLINE`, `read_errors`: `0`, `write_errors`: `0`, `checksum_errors`: `0`, `slow_ios`: `0`}},
					},
					spares: []testVdev{
						{`sdy1`, map[string]string{`state`: `AVAIL`}},
						{`sdz1`, map[string]string{`state`: `INUSE`}},
					},
				},
			},
			metricResults: `# HELP zfs_pool_data_errors Number of data errors in the pool, as listed by zpool status -v.
# TYPE zfs_pool_data_errors gauge
zfs_pool_data_errors{pool="testpool"} 2
# HELP zfs_pool_scan_end_time_seconds Time the most recent scrub or resilver ended, in seconds since the epoch, or 0 while it is running.
# TYPE zfs_pool_scan_end_time_seconds gauge
zfs_pool_scan_end_time_seconds{function="SCRUB",pool="testpool"} 1.796570622e+09
# HELP zfs_pool_scan_errors Number of errors found by the most recent scrub or resilver.
# TYPE zfs_pool_scan_errors gauge
zfs_pool_scan_errors{function="SCRUB",pool="testpool"} 1
# HELP zfs_pool_scan_examined_bytes Bytes the most recent scrub or resilver has examined.
# TYPE zfs_pool_scan_examined_bytes gauge
zfs_pool_scan_examined_bytes{function="SCRUB",pool="testpool"} 4096
# HELP zfs_pool_scan_issued_bytes Bytes the most recent scrub or resilver has issued, its progress is the ratio of issued to examine.
# TYPE zfs_pool_scan_issued_bytes gauge
zfs_pool_scan_issued_bytes{function="SCRUB",pool="testpool"} 4096
# HELP zfs_pool_scan_processed_bytes Bytes repaired by the most recent scrub, or resilvered by the most recent resilver.
# TYPE zfs_pool_scan_processed_bytes gauge
zfs_pool_scan_processed_bytes{function="SCRUB",pool="testpool"} 512
# HELP zfs_pool_scan_start_time_seconds Time the most recent scrub or resilver started, in seconds since the epoch.
# TYPE zfs_pool_scan_start_time_seconds gauge
zfs_pool_scan_start_time_seconds{function="SCRUB",pool="testpool"} 1.796510178e+09
# HELP zfs_pool_scan_state State of the most recent scrub or resilver [0: NONE, 1: SCANNING, 2: FINISHED, 3: CANCELED, 4: ERRORSCRUBBING].
# TYPE zfs_pool_scan_state gauge
zfs_pool_scan_state{function="SCRUB",pool="testpool"} 2
# HELP zfs_pool_scan_to_examine_bytes Bytes the most recent scrub or resilver has to examine.
# TYPE zfs_pool_scan_to_examine_bytes gauge
zfs_pool_scan_to_examine_bytes{function="SCRUB",pool="testpool"} 4096
# HELP zfs_vdev_checksum_errors_total Number of checksum errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_checksum_errors_total counter
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="disk",vdev="sda1"} 3
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="root",vdev="testpool"} 0
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="spare",vdev="spare-0"} 0
zfs_vdev_checksum_errors_total{class="spare",pool="testpool",type="disk",vdev="sdz1"} 0
# HELP zfs_vdev_read_errors_total Number of read errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_read_errors_total counter
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="disk",vdev="sda1"} 8
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="root",vdev="testpool"} 0
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="spare",vdev="spare-0"} 0
zfs_vdev_read_errors_total{class="spare",pool="testpool",type="disk",vdev="sdz1"} 0
# HELP zfs_vdev_slow_ios_total Number of slow I/Os on the leaf vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_slow_ios_total counter
zfs_vdev_slow_ios_total{class="normal",pool="testpool",type="disk",vdev="sda1"} 2
zfs_vdev_slow_ios_total{class="spare",pool="testpool",type="disk",vdev="sdz1"} 0
# HELP zfs_vdev_spare_state State of the spare in the pool's spares list [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: UNAVAIL, 5: REMOVED, 6: SUSPENDED, 7: AVAIL, 8: INUSE].
# TYPE zfs_vdev_spare_state gauge
zfs_vdev_spare_state{pool="testpool",vdev="sdy1"} 7
zfs_vdev_spare_state{pool="testpool",vdev="sdz1"} 8
# HELP zfs_vdev_state State of the vdev [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: UNAVAIL, 5: REMOVED, 6: SUSPENDED, 7: AVAIL, 8: INUSE].
# TYPE zfs_vdev_state gauge
zfs_vdev_state{class="normal",pool="testpool",type="disk",vdev="sda1"} 2
zfs_vdev_state{class="normal",pool="testpool",type="root",vdev="testpool"} 1
zfs_vdev_state{class="normal",pool="testpool",type="spare",vdev="spare-0"} 1
zfs_vdev_state{class="spare",pool="testpool",type="disk",vdev="sdz1"} 0
# HELP zfs_vdev_write_errors_total Number of write errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_write_errors_total counter
zfs_vdev_write_errors_total{class="normal",pool="testpool",type="disk",vdev="sda1"} 1
zfs_vdev_write_errors_total{class="normal",pool="testpool",type="root",vdev="testpool"} 0
zfs_vdev_write_errors_total{class="normal",pool="testpool",type="spare",vdev="spare-0"} 0
zfs_vdev_write_errors_total{class="spare",pool="testpool",type="disk",vdev="sdz1"} 0
`,
		},
		{
			name:           `selected properties`,
			pools:          []string{`testpool`},
			propsRequested: []string{`vdev.read_errors`},
			metricNames:    []string{`zfs_pool_data_errors`, `zfs_pool_scan_state`, `zfs_vdev_state`, `zfs_vdev_read_errors_total`, `zfs_vdev_spare_state`},
			statusResults: map[string]testPoolStatus{
				`testpool`: {
					props: map[string]string{`error_count`: `0`},
					scan:  map[string]string{`function`: `SCRUB`, `state`: `SCANNING`},
					vdevs: []testVdev{
						{`sda1`, map[string]string{`vdev_type`: `disk`, `class`: `normal`, `state`: `ONLINE`, `read_errors`: `5`}},
					},
					spares: []testVdev{
						{`sdy1`, map[string]string{`state`: `AVAIL`}},
					},
				},
			},
			metricResults: `# HELP zfs_vdev_read_errors_total Number of read errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_read_errors_total counter
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="disk",vdev="sda1"} 5
`,
		},
		{
			name:           `never scanned`,
			pools:          []string{`testpool1`, `testpool2`},
			propsRequested: []string{`error_count`, `scan.state`},
			metricNames:    []string{`zfs_pool_data_errors`, `zfs_pool_scan_state`},
			statusResults: map[string]testPoolStatus{
				`testpool1`: {
					props: map[string]string{`error_count`: `0`},
					scan:  map[string]string{},
				},
				`testpool2`: {
					props: map[string]string{`error_count`: `1`},
					scan:  map[string]string{`function`: `RESILVER`, `state`: `SCANNING`},
				},
			},
			metricResults: `# HELP zfs_pool_data_errors Number of data errors in the pool, as listed by zpool status -v.
# TYPE zfs_pool_data_errors gauge
zfs_pool_data_errors{pool="testpool1"} 0
zfs_pool_data_errors{pool="testpool2"} 1
# HELP zfs_pool_scan_state State of the most recent scrub or resilver [0: NONE, 1: SCANNING, 2: FINISHED, 3: CANCELED, 4: ERRORSCRUBBING].
# TYPE zfs_pool_scan_state gauge
zfs_pool_scan_state{function="RESILVER",pool="testpool2"} 1
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl, ctx := gomock.WithContext(context.Background(), t)
			zfsClient := mock_zfs.NewMockClient(ctrl)
			config := defaultConfig(zfsClient)

			zfsClient.EXPECT().PoolNames().Return(tc.pools, nil).Times(1)
			for _, pool := range tc.pools {
				zfsPool := mock_zfs.NewMockPool(ctrl)
				zfsPool.EXPECT().Status().Return(newMockStatus(ctrl, tc.statusResults[pool]), nil).Times(1)
				zfsClient.EXPECT().Pool(pool).Return(zfsPool).Times(1)
			}

			collector, err := NewZFS(config)
			if err != nil {
				t.Fatal(err)
			}
			collector.Collectors = map[string]State{
				`pool-status`: {
					Name:       `pool-status`,
					Enabled:    boolPointer(true),
					Properties: stringPointer(strings.Join(tc.propsRequested, `,`)),
					factory:    newPoolStatusCollector,
				},
			}

			if err = callCollector(ctx, collector, []byte(tc.metricResults), tc.metricNames); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPoolStatusErrors(t *testing.T) {
	t.Run(`status fails`, func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		want := errors.New(`invalid option 'j'`)
		zfsPool := mock_zfs.NewMockPool(ctrl)
		zfsPool.EXPECT().Status().Return(nil, want).Times(1)
		zfsClient := mock_zfs.NewMockClient(ctrl)
		zfsClient.EXPECT().Pool(`testpool`).Return(zfsPool).Times(1)

		c, err := newPoolStatusCollector(logger, zfsClient, strings.Split(defaultPoolStatusProps, `,`))
		if err != nil {
			t.Fatal(err)
		}
		if err = c.update(make(chan metric, 1), []string{`testpool`}, nil); !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
	})

	t.Run(`unknown state`, func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		zfsPool := mock_zfs.NewMockPool(ctrl)
		zfsPool.EXPECT().Status().Return(newMockStatus(ctrl, testPoolStatus{
			props: map[string]string{},
			scan:  map[string]string{`function`: `SCRUB`, `state`: `BOGUS`},
		}), nil).Times(1)
		zfsClient := mock_zfs.NewMockClient(ctrl)
		zfsClient.EXPECT().Pool(`testpool`).Return(zfsPool).Times(1)

		c, err := newPoolStatusCollector(logger, zfsClient, []string{`scan.state`})
		if err != nil {
			t.Fatal(err)
		}
		if err = c.update(make(chan metric, 1), []string{`testpool`}, nil); err == nil {
			t.Fatal("unknown scan state did not return an error")
		}
	})

	t.Run(`unknown group`, func(t *testing.T) {
		t.Parallel()
		if _, err := newPoolStatusCollector(logger, nil, []string{`bogus.state`}); err == nil {
			t.Fatal("unknown property group did not return an error")
		}
	})
}

func newMockStatus(ctrl *gomock.Controller, s testPoolStatus) zfs.Status {
	status := mock_zfs.NewMockStatus(ctrl)
	status.EXPECT().Properties().Return(s.props).Times(1)
	status.EXPECT().ScanProperties().Return(s.scan).Times(1)
	status.EXPECT().Vdevs().Return(newMockVdevs(ctrl, s.vdevs)).MaxTimes(1)
	status.EXPECT().Spares().Return(newMockVdevs(ctrl, s.spares)).MaxTimes(1)

	return status
}

func newMockVdevs(ctrl *gomock.Controller, vdevs []testVdev) []zfs.VdevProperties {
	result := make([]zfs.VdevProperties, len(vdevs))
	for i, v := range vdevs {
		vdev := mock_zfs.NewMockVdevProperties(ctrl)
		vdev.EXPECT().VdevName().Return(v.name).Times(1)
		vdev.EXPECT().Properties().Return(v.props).Times(1)
		result[i] = vdev
	}

	return result
}
