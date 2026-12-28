package zfs

import (
	"encoding/json"
	"testing"
)

// TestFields checks the tags on every properties struct, so a tag mistake
// fails here, not at startup.
func TestFields(t *testing.T) {
	if _, err := Fields[PoolProperties](); err != nil {
		t.Error(err)
	}
	if _, err := Fields[DatasetProperties](); err != nil {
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
