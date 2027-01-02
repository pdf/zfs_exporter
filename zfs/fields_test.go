package zfs

import (
	"encoding/json"
	"errors"
	"testing"
)

// TestFields checks the tags on every properties struct, so a tag mistake
// fails here, not at startup.
func TestFields(t *testing.T) {
	if _, err := Fields[PoolProperties](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[PoolStatus](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[ScanStatus](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[VdevStatus](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[SpareStatus](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[DatasetProperties](); err != nil {
		t.Error(err)
	}
	if _, err := LabelFields[PoolProperties](); err != nil {
		t.Error(err)
	}
	if _, err := LabelFields[PoolStatus](); err != nil {
		t.Error(err)
	}
	if _, err := LabelFields[DatasetProperties](); err != nil {
		t.Error(err)
	}
}

// floatOnly has Float64 but cannot be parsed.
type floatOnly struct{}

func (floatOnly) Float64() (float64, bool) { return 0, false }

func TestFieldsRejectsBadTags(t *testing.T) {
	for name, check := range map[string]func() error{
		"metric on a type without Float64": func() error {
			_, err := Fields[struct {
				Name string `json:"name" zfs_metric:"name" zfs_help:"A plain string."`
			}]()
			return err
		},
		"metric on a type without UnmarshalText": func() error {
			_, err := Fields[struct {
				Used floatOnly `json:"used" zfs_metric:"used_bytes" zfs_help:"Float64 only."`
			}]()
			return err
		},
		"zfs_prop without zfs_metric": func() error {
			_, err := Fields[struct {
				Used Uint64 `zfs_prop:"used"`
			}]()
			return err
		},
		"JSONOnly metric on a type without Float64": func() error {
			_, err := Fields[struct {
				Name JSONOnly[string] `json:"name" zfs_metric:"name" zfs_help:"A plain string."`
			}]()
			return err
		},
		"metric without a property name": func() error {
			_, err := Fields[struct {
				Used Uint64 `zfs_metric:"used_bytes" zfs_help:"No zfs_prop or json name."`
			}]()
			return err
		},
		"metric without help": func() error {
			_, err := Fields[struct {
				Used Uint64 `json:"used" zfs_metric:"used_bytes"`
			}]()
			return err
		},
		"label on a type without Label": func() error {
			_, err := LabelFields[struct {
				Used Uint64 `json:"used" zfs_label:"used"`
			}]()
			return err
		},
		"JSONOnly label on a type without Label": func() error {
			_, err := LabelFields[struct {
				Used JSONOnly[Uint64] `json:"used" zfs_label:"used"`
			}]()
			return err
		},
		"label without a property name": func() error {
			_, err := LabelFields[struct {
				Path String `zfs_label:"path"`
			}]()
			return err
		},
		"label and metric": func() error {
			_, err := LabelFields[struct {
				Path String `json:"path" zfs_label:"path" zfs_metric:"path" zfs_help:"Both."`
			}]()
			return err
		},
		"unknown kind": func() error {
			_, err := Fields[struct {
				Used Uint64 `json:"used" zfs_metric:"used_bytes" zfs_help:"Used." zfs_kind:"histogram"`
			}]()
			return err
		},
	} {
		if check() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// TestFieldsNames checks where a field's property name comes from.
func TestFieldsNames(t *testing.T) {
	fields, err := Fields[struct {
		Used  Uint64          `json:"used" zfs_metric:"used_bytes" zfs_help:"Named by json."`
		GUID  Uint64          `json:"pool_guid" zfs_prop:"guid" zfs_metric:"guid" zfs_help:"zfs_prop overrides json."`
		Label string          `json:"name"`
		Tree  map[string]bool `json:"vdevs"`
	}]()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range fields {
		names = append(names, f.Prop)
	}
	if len(names) != 2 || names[0] != "used" || names[1] != "guid" {
		t.Errorf("property names = %v, want [used guid]: fields without zfs_metric or zfs_prop have none", names)
	}
}

// TestUnset checks that "-" and "none" leave a value unset, so it is not
// reported, from both backends.
func TestUnset(t *testing.T) {
	var p PoolProperties
	if err := setProperty(&p, "expandsize", "-"); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.ExpandSize.Float64(); ok {
		t.Error("text: expandsize \"-\" is reported")
	}
	var d DatasetProperties
	if err := json.Unmarshal([]byte(`{"snapshot_limit": {"value": "none", "source": {"type": "DEFAULT", "data": "-"}}}`), &d); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.SnapshotLimit.Float64(); ok {
		t.Error("json: snapshot_limit \"none\" is reported")
	}
}

// TestString checks label values from both backends.
func TestString(t *testing.T) {
	for value, want := range map[string]string{
		"/tank/home": "/tank/home",
		"none":       "none",
		"legacy":     "legacy",
		"-":          "",
	} {
		var text, js DatasetProperties
		if err := setProperty(&text, "mountpoint", value); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(`{"mountpoint": {"value": "`+value+`", "source": {"type": "LOCAL", "data": "-"}}}`), &js); err != nil {
			t.Fatal(err)
		}
		if text.Mountpoint.Label() != want || js.Mountpoint.Label() != want {
			t.Errorf("mountpoint %q = %q from text, %q from JSON, want %q", value, text.Mountpoint.Label(), js.Mountpoint.Label(), want)
		}
	}

	// Prometheus rejects label values that are not UTF-8.
	var d DatasetProperties
	if err := setProperty(&d, "mountpoint", "/tank/\xff"); err != nil {
		t.Fatal(err)
	}
	if got, want := d.Mountpoint.Label(), "/tank/\uFFFD"; got != want {
		t.Errorf("mountpoint = %q, want %q", got, want)
	}
}

// TestFieldsJSONOnly checks that a JSONOnly field is marked, and keeps the legend of
// the type it wraps.
func TestFieldsJSONOnly(t *testing.T) {
	fields, err := Fields[struct {
		State JSONOnly[PoolHealth] `json:"state" zfs_metric:"state" zfs_help:"State."`
		Size  Uint64               `json:"size" zfs_metric:"size_bytes" zfs_help:"Size."`
	}]()
	if err != nil {
		t.Fatal(err)
	}
	if !fields[0].JSONOnly || fields[1].JSONOnly {
		t.Errorf("JSONOnly = %v, %v, want true, false", fields[0].JSONOnly, fields[1].JSONOnly)
	}
	if want := "State [" + PoolOnline.Legend() + "]."; fields[0].Help != want {
		t.Errorf("Help = %q, want %q", fields[0].Help, want)
	}
}

// TestLabelFieldsJSONOnly checks that a JSONOnly label is marked, and reports
// the value of the type it wraps.
func TestLabelFieldsJSONOnly(t *testing.T) {
	type entity struct {
		Path JSONOnly[String] `json:"path" zfs_label:"path"`
		Name String           `json:"name" zfs_label:"name"`
	}
	fields, err := LabelFields[entity]()
	if err != nil {
		t.Fatal(err)
	}
	if !fields[0].JSONOnly || fields[1].JSONOnly {
		t.Errorf("JSONOnly = %v, %v, want true, false", fields[0].JSONOnly, fields[1].JSONOnly)
	}
	var v entity
	if err = json.Unmarshal([]byte(`{"path": {"value": "/tank"}}`), &v); err != nil {
		t.Fatal(err)
	}
	if got := fields[0].Value(&v); got != "/tank" {
		t.Errorf("Value() = %q, want /tank", got)
	}
}

func TestJSONOnlyRejectsText(t *testing.T) {
	var s PoolStatus
	if err := setProperty(&s, "error_count", "3"); !errors.Is(err, ErrRequiresJSON) {
		t.Errorf("setProperty() = %v, want ErrRequiresJSON", err)
	}
}
