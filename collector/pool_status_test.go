package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/pdf/zfs_exporter/v3/zfs/mock_zfs"
	"go.uber.org/mock/gomock"
)

func poolStatusState(props string) map[string]State {
	return map[string]State{
		`pool-status`: {
			Name:       `pool-status`,
			Enabled:    boolPointer(true),
			Properties: stringPointer(props),
			factory:    newPoolStatusCollector,
		},
	}
}

func TestPoolStatusMetrics(t *testing.T) {
	ctrl, ctx := gomock.WithContext(context.Background(), t)
	client := mock_zfs.NewMockClient(ctrl)
	client.EXPECT().HasJSON().Return(true).AnyTimes()
	client.EXPECT().PoolNames().Return([]string{`testpool1`, `testpool2`}, nil)
	for name, count := range map[string]string{`testpool1`: `0`, `testpool2`: `3`} {
		pool := mock_zfs.NewMockPool(ctrl)
		pool.EXPECT().Status().Return(decodeProperties[zfs.PoolStatus](t, map[string]string{`error_count`: count}), nil)
		client.EXPECT().Pool(name).Return(pool)
	}

	c, err := NewZFS(defaultConfig(client))
	if err != nil {
		t.Fatal(err)
	}
	c.Collectors = poolStatusState(defaultPoolStatusProps)
	if err = callCollector(ctx, c, []byte(`# HELP zfs_pool_error_count Number of known data errors in the pool.
# TYPE zfs_pool_error_count gauge
zfs_pool_error_count{pool="testpool1"} 0
zfs_pool_error_count{pool="testpool2"} 3
`), []string{`zfs_pool_error_count`}); err != nil {
		t.Fatal(err)
	}
}

func TestPoolStatusError(t *testing.T) {
	errStatus := errors.New(`status failed`)
	ctrl := gomock.NewController(t)
	client := mock_zfs.NewMockClient(ctrl)
	client.EXPECT().HasJSON().Return(true).AnyTimes()
	pool := mock_zfs.NewMockPool(ctrl)
	pool.EXPECT().Status().Return(nil, errStatus)
	client.EXPECT().Pool(`testpool`).Return(pool)

	c, err := newPoolStatusCollector(logger, client, []string{`error_count`})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.update(nil, []string{`testpool`}, nil); !errors.Is(err, errStatus) {
		t.Errorf("update() = %v, want %v", err, errStatus)
	}
}

// TestPoolStatusNoJSON checks that without JSON output, the collector warns
// once at startup and does not query the client.
func TestPoolStatusNoJSON(t *testing.T) {
	client := mock_zfs.NewMockClient(gomock.NewController(t))
	client.EXPECT().HasJSON().Return(false).AnyTimes()

	var log bytes.Buffer
	if err := checkCollectors(slog.New(slog.NewTextHandler(&log, nil)), poolStatusState(defaultPoolStatusProps), client); err != nil {
		t.Fatal(err)
	}
	if out := log.String(); strings.Count(out, `level=WARN`) != 1 || !strings.Contains(out, `collector=pool-status properties=error_count`) {
		t.Errorf("log = %q, want one warning for error_count", out)
	}

	c, err := newPoolStatusCollector(logger, client, []string{`error_count`})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.update(nil, []string{`testpool`}, nil); err != nil {
		t.Errorf("update() = %v, want none", err)
	}
}

// TestSelectedSkipsJSONOnly checks that without JSON output, only the
// properties that need it are skipped.
func TestSelectedSkipsJSONOnly(t *testing.T) {
	type entity struct {
		Size   zfs.Uint64               `json:"size" zfs_metric:"size" zfs_help:"Size."`
		Errors zfs.JSONOnly[zfs.Uint64] `json:"errors" zfs_metric:"errors" zfs_help:"Errors."`
	}
	client := mock_zfs.NewMockClient(gomock.NewController(t))
	client.EXPECT().HasJSON().Return(false).AnyTimes()

	s, err := newMetricFields[entity](`test`).selected(`test`, client, []string{`errors`, `size`})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.props, []string{`size`}) || !slices.Equal(s.metrics.props(), s.props) || !slices.Equal(s.skipped(), []string{`errors`}) {
		t.Errorf("props = %v, metrics = %v, skipped = %v, want size, size, errors", s.props, s.metrics.props(), s.skipped())
	}
}

const testPoolStatusJSON = `{
	"scan_stats": {"function": "SCRUB", "state": "FINISHED", "start_time": "1700000000", "end_time": "1700003600", "to_examine": "4096", "examined": "4096", "issued": "4096", "processed": "512", "errors": "1"},
	"vdevs": {"tank": {"name": "tank", "vdev_type": "root", "class": "normal", "state": "DEGRADED", "read_errors": "0", "write_errors": "0", "checksum_errors": "0", "vdevs": {
		"mirror-0": {"name": "mirror-0", "vdev_type": "mirror", "class": "normal", "state": "DEGRADED", "read_errors": "0", "write_errors": "0", "checksum_errors": "0", "vdevs": {
			"sda": {"name": "sda", "vdev_type": "disk", "class": "normal", "state": "CANT_OPEN", "read_errors": "4", "write_errors": "1", "checksum_errors": "2", "slow_ios": "3"},
			"sdb": {"name": "sdb", "vdev_type": "disk", "class": "normal", "state": "ONLINE", "read_errors": "0", "write_errors": "0", "checksum_errors": "0", "slow_ios": "0"}
		}}
	}}},
	"logs": {"nvme0n1": {"name": "nvme0n1", "vdev_type": "disk", "class": "log", "state": "ONLINE", "read_errors": "0", "write_errors": "0", "checksum_errors": "0", "slow_ios": "0"}},
	"spares": {"sdc": {"name": "sdc", "vdev_type": "disk", "class": "spare", "state": "AVAIL"}}
}`

func testPoolStatus(t *testing.T, out string) *zfs.PoolStatus {
	t.Helper()
	var s zfs.PoolStatus
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func TestPoolStatusDetailMetrics(t *testing.T) {
	testCases := []struct {
		name      string
		collector string
		factory   factoryFunc
		props     string
		status    string
		metrics   []string
		want      string
	}{
		{
			name:      `scan`,
			collector: `pool-status-scan`,
			factory:   newPoolStatusScanCollector,
			props:     defaultPoolStatusScanProps,
			status:    testPoolStatusJSON,
			metrics:   []string{`zfs_pool_scan_state`, `zfs_pool_scan_end_time_seconds`, `zfs_pool_scan_errors`},
			want: `# HELP zfs_pool_scan_end_time_seconds Time the most recent scrub or resilver ended, in seconds since the epoch, or 0 while it is running.
# TYPE zfs_pool_scan_end_time_seconds gauge
zfs_pool_scan_end_time_seconds{function="SCRUB",pool="testpool"} 1.7000036e+09
# HELP zfs_pool_scan_errors Number of errors found by the most recent scrub or resilver.
# TYPE zfs_pool_scan_errors gauge
zfs_pool_scan_errors{function="SCRUB",pool="testpool"} 1
# HELP zfs_pool_scan_state State of the most recent scrub or resilver [0: NONE, 1: SCANNING, 2: FINISHED, 3: CANCELED, 4: ERRORSCRUBBING].
# TYPE zfs_pool_scan_state gauge
zfs_pool_scan_state{function="SCRUB",pool="testpool"} 2
`,
		},
		{
			name:      `never scanned`,
			collector: `pool-status-scan`,
			factory:   newPoolStatusScanCollector,
			props:     defaultPoolStatusScanProps,
			status:    `{"vdevs": {}}`,
			metrics:   []string{`zfs_pool_scan_state`},
		},
		{
			name:      `vdev`,
			collector: `pool-status-vdev`,
			factory:   newPoolStatusVdevCollector,
			props:     defaultPoolStatusVdevProps,
			status:    testPoolStatusJSON,
			metrics:   []string{`zfs_vdev_state`, `zfs_vdev_read_errors_total`, `zfs_vdev_slow_ios_total`},
			want: `# HELP zfs_vdev_read_errors_total Number of read errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_read_errors_total counter
zfs_vdev_read_errors_total{class="log",pool="testpool",type="disk",vdev="nvme0n1"} 0
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="disk",vdev="sda"} 4
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="disk",vdev="sdb"} 0
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="mirror",vdev="mirror-0"} 0
zfs_vdev_read_errors_total{class="normal",pool="testpool",type="root",vdev="tank"} 0
# HELP zfs_vdev_slow_ios_total Number of slow I/Os on the leaf vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_slow_ios_total counter
zfs_vdev_slow_ios_total{class="log",pool="testpool",type="disk",vdev="nvme0n1"} 0
zfs_vdev_slow_ios_total{class="normal",pool="testpool",type="disk",vdev="sda"} 3
zfs_vdev_slow_ios_total{class="normal",pool="testpool",type="disk",vdev="sdb"} 0
# HELP zfs_vdev_state State of the vdev [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: CANT_OPEN, 5: REMOVED, 6: CLOSED, 7: UNKNOWN, 8: AVAIL, 9: INUSE].
# TYPE zfs_vdev_state gauge
zfs_vdev_state{class="log",pool="testpool",type="disk",vdev="nvme0n1"} 0
zfs_vdev_state{class="normal",pool="testpool",type="disk",vdev="sda"} 4
zfs_vdev_state{class="normal",pool="testpool",type="disk",vdev="sdb"} 0
zfs_vdev_state{class="normal",pool="testpool",type="mirror",vdev="mirror-0"} 1
zfs_vdev_state{class="normal",pool="testpool",type="root",vdev="tank"} 1
`,
		},
		{
			name:      `vdev selected properties`,
			collector: `pool-status-vdev`,
			factory:   newPoolStatusVdevCollector,
			props:     `checksum_errors`,
			status:    testPoolStatusJSON,
			metrics:   []string{`zfs_vdev_state`, `zfs_vdev_checksum_errors_total`},
			want: `# HELP zfs_vdev_checksum_errors_total Number of checksum errors on the vdev, reset by zpool clear and when the pool is imported.
# TYPE zfs_vdev_checksum_errors_total counter
zfs_vdev_checksum_errors_total{class="log",pool="testpool",type="disk",vdev="nvme0n1"} 0
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="disk",vdev="sda"} 2
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="disk",vdev="sdb"} 0
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="mirror",vdev="mirror-0"} 0
zfs_vdev_checksum_errors_total{class="normal",pool="testpool",type="root",vdev="tank"} 0
`,
		},
		{
			name:      `spare`,
			collector: `pool-status-spare`,
			factory:   newPoolStatusSpareCollector,
			props:     defaultPoolStatusSpareProps,
			status:    testPoolStatusJSON,
			metrics:   []string{`zfs_vdev_spare_state`},
			want: `# HELP zfs_vdev_spare_state State of the hot spare [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: CANT_OPEN, 5: REMOVED, 6: CLOSED, 7: UNKNOWN, 8: AVAIL, 9: INUSE].
# TYPE zfs_vdev_spare_state gauge
zfs_vdev_spare_state{pool="testpool",vdev="sdc"} 8
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, ctx := gomock.WithContext(context.Background(), t)
			client := mock_zfs.NewMockClient(ctrl)
			client.EXPECT().HasJSON().Return(true).AnyTimes()
			client.EXPECT().PoolNames().Return([]string{`testpool`}, nil)
			pool := mock_zfs.NewMockPool(ctrl)
			pool.EXPECT().Status().Return(testPoolStatus(t, tc.status), nil)
			client.EXPECT().Pool(`testpool`).Return(pool)

			c, err := NewZFS(defaultConfig(client))
			if err != nil {
				t.Fatal(err)
			}
			c.Collectors = map[string]State{
				tc.collector: {
					Name:       tc.collector,
					Enabled:    boolPointer(true),
					Properties: stringPointer(tc.props),
					factory:    tc.factory,
				},
			}
			if err = callCollector(ctx, c, []byte(tc.want), tc.metrics); err != nil {
				t.Fatal(err)
			}
		})
	}
}
