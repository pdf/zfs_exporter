package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

var logger = slog.New(slog.NewTextHandler(io.Discard, nil))

func callCollector(ctx context.Context, collector prometheus.Collector, metricResults []byte, metricNames []string) error {
	result := make(chan error)
	go func() {
		result <- testutil.CollectAndCompare(collector, bytes.NewBuffer(metricResults), metricNames...)
	}()

	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func defaultConfig(z zfs.Client) ZFSConfig {
	return ZFSConfig{
		DisableMetrics: true,
		Deadline:       5 * time.Minute,
		Logger:         logger,
		ZFSClient:      z,
	}
}

func stringPointer(s string) *string {
	return &s
}

func boolPointer(b bool) *bool {
	return &b
}

// decodeProperties fills an entity struct from property values, as `zpool
// get -jp` or `zfs get -jp` would.
func decodeProperties[T any](t *testing.T, values map[string]string) *T {
	t.Helper()
	b, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return &v
}
