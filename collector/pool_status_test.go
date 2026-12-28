package collector

import (
	"bytes"
	"context"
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
