package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/pdf/zfs_exporter/v3/zfs/mock_zfs"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"go.uber.org/mock/gomock"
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

// TestSelectedJSONOnlyLabel checks that a JSONOnly label is selected with JSON
// output, and without it is skipped and left empty.
func TestSelectedJSONOnlyLabel(t *testing.T) {
	type entity struct {
		Size zfs.Uint64               `json:"size" zfs_metric:"size_bytes" zfs_help:"Size."`
		Path zfs.JSONOnly[zfs.String] `json:"path" zfs_label:"path"`
	}
	for _, hasJSON := range []bool{true, false} {
		client := mock_zfs.NewMockClient(gomock.NewController(t))
		client.EXPECT().HasJSON().Return(hasJSON).Times(1)
		s, err := newMetricFields[entity](`test`).selected(`test`, client, []string{`path`, `size`})
		if err != nil {
			t.Fatal(err)
		}
		wantProps, wantSkip, wantLabel := []string{`path`, `size`}, []string(nil), `/tank`
		values := map[string]string{`size`: `1`, `path`: `/tank`}
		if !hasJSON {
			wantProps, wantSkip, wantLabel = []string{`size`}, []string{`path`}, ``
			delete(values, `path`)
		}
		if !slices.Equal(s.props, wantProps) || !slices.Equal(s.skipped(), wantSkip) {
			t.Errorf("HasJSON %v: props = %v, skipped = %v, want %v, %v", hasJSON, s.props, s.skipped(), wantProps, wantSkip)
		}

		if got := s.fields.labels[0].Value(decodeProperties[entity](t, values)); got != wantLabel {
			t.Errorf("HasJSON %v: path label = %q, want %q", hasJSON, got, wantLabel)
		}
	}
}
