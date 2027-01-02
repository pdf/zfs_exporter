package zfs

import (
	"fmt"
	"sort"
	"strings"
)

// DatasetKind enum of supported dataset types
type DatasetKind string

const (
	// DatasetFilesystem enum entry
	DatasetFilesystem DatasetKind = `filesystem`
	// DatasetVolume enum entry
	DatasetVolume DatasetKind = `volume`
	// DatasetSnapshot enum entry
	DatasetSnapshot DatasetKind = `snapshot`
)

// Keystatus enum contains keystatus string value. It is also the type of the
// keystatus property: it parses the value and reports it as a code.
type Keystatus string

const (
	KeystatusNone        Keystatus = `none`
	KeystatusAvailable   Keystatus = `available`
	KeystatusUnavailable Keystatus = `unavailable`
)

// keystatuses are the statuses in code order.
var keystatuses = []Keystatus{KeystatusNone, KeystatusAvailable, KeystatusUnavailable}

func (k *Keystatus) UnmarshalJSON(b []byte) error { return unmarshalValue(b, k) }

// UnmarshalText reads "-", which unencrypted datasets report, as none: a
// real state, not an unset value, so it is reported.
func (k *Keystatus) UnmarshalText(b []byte) error {
	s := Keystatus(b)
	if s == `-` {
		s = KeystatusNone
	}
	if _, ok := enum(keystatuses, s); !ok {
		return fmt.Errorf("unknown keystatus: %s", b)
	}
	*k = s
	return nil
}

// Float64 returns the status code; ok is false when the property was not
// requested.
func (k Keystatus) Float64() (float64, bool) { return enum(keystatuses, k) }

func (Keystatus) Legend() string { return legend(keystatuses) }

// DatasetProperties holds a dataset's properties from `zfs get`. Only the
// requested properties are set.
type DatasetProperties struct {
	Name string `json:"-"` // set from the output, not a property

	Available            Uint64     `json:"available" zfs_metric:"available_bytes" zfs_help:"The amount of space in bytes available to the dataset and all its children."`
	CompressRatio        Multiplier `json:"compressratio" zfs_metric:"compression_ratio" zfs_help:"The ratio of compressed size vs uncompressed size for this dataset."`
	Creation             Uint64     `json:"creation" zfs_metric:"creation_timestamp" zfs_help:"The unix timestamp when this dataset was created."`
	Keystatus            Keystatus  `json:"keystatus" zfs_metric:"keystatus" zfs_help:"Indicates if the encryption key is currently loaded."`
	LogicalReferenced    Uint64     `json:"logicalreferenced" zfs_metric:"logical_referenced_bytes" zfs_help:"The amount of space that is \"logically\" accessible by this dataset. See the \"referenced_bytes\" property."`
	LogicalUsed          Uint64     `json:"logicalused" zfs_metric:"logical_used_bytes" zfs_help:"The amount of space in bytes that is \"logically\" consumed by this dataset and all its descendents. See the \"used_bytes\" property."`
	Mountpoint           String     `json:"mountpoint" zfs_label:"mountpoint"`
	Quota                Uint64     `json:"quota" zfs_metric:"quota_bytes" zfs_help:"The maximum amount of space in bytes this dataset and its descendents can consume."`
	RefCompressRatio     Multiplier `json:"refcompressratio" zfs_metric:"referenced_compression_ratio" zfs_help:"The ratio of compressed size vs uncompressed size for the referenced space of this dataset. See also the \"compression_ratio\" property."`
	Referenced           Uint64     `json:"referenced" zfs_metric:"referenced_bytes" zfs_help:"The amount of data in bytes that is accessible by this dataset, which may or may not be shared with other datasets in the pool."`
	RefQuota             Uint64     `json:"refquota" zfs_metric:"referenced_quota_bytes" zfs_help:"The maximum amount of space in bytes this dataset can consume."`
	RefReservation       Uint64     `json:"refreservation" zfs_metric:"referenced_reservation_bytes" zfs_help:"The minimum amount of space in bytes guaranteed to this dataset."`
	Reservation          Uint64     `json:"reservation" zfs_metric:"reservation_bytes" zfs_help:"The minimum amount of space in bytes guaranteed to a dataset and its descendants."`
	SnapshotCount        Uint64     `json:"snapshot_count" zfs_metric:"snapshot_count_total" zfs_help:"The total number of snapshots that exist under this location in the dataset tree. This value is only available when a snapshot_limit has been set somewhere in the tree under which the dataset resides."`
	SnapshotLimit        Uint64     `json:"snapshot_limit" zfs_metric:"snapshot_limit_total" zfs_help:"The total limit on the number of snapshots that can be created on a dataset and its descendents."`
	Used                 Uint64     `json:"used" zfs_metric:"used_bytes" zfs_help:"The amount of space in bytes consumed by this dataset and all its descendents."`
	UsedByChildren       Uint64     `json:"usedbychildren" zfs_metric:"used_by_children_bytes" zfs_help:"The amount of space in bytes used by children of this dataset, which would be freed if all the dataset's children were destroyed."`
	UsedByDataset        Uint64     `json:"usedbydataset" zfs_metric:"used_by_dataset_bytes" zfs_help:"The amount of space in bytes used by this dataset itself, which would be freed if the dataset were destroyed."`
	UsedByRefReservation Uint64     `json:"usedbyrefreservation" zfs_metric:"used_by_referenced_reservation_bytes" zfs_help:"The amount of space in bytes used by a refreservation set on this dataset, which would be freed if the refreservation was removed."`
	UsedBySnapshots      Uint64     `json:"usedbysnapshots" zfs_metric:"used_by_snapshot_bytes" zfs_help:"The amount of space in bytes consumed by snapshots of this dataset."`
	VolSize              Uint64     `json:"volsize" zfs_metric:"volume_size_bytes" zfs_help:"The logical size in bytes of this volume."`
	Written              Uint64     `json:"written" zfs_metric:"written_bytes" zfs_help:"The amount of referenced space in bytes written to this dataset since the previous snapshot."`
}

type datasetsImpl struct {
	run  Runner
	pool string
	kind DatasetKind
}

func (d datasetsImpl) Pool() string {
	return d.pool
}

func (d datasetsImpl) Kind() DatasetKind {
	return d.kind
}

func (d datasetsImpl) Properties(props ...string) ([]*DatasetProperties, error) {
	handler := &datasetHandler{store: map[string]*DatasetProperties{}}
	if err := execute(d.run, d.pool, handler, `zfs`, `get`, `-Hprt`, string(d.kind), `-o`, `name,property,value`, strings.Join(props, `,`)); err != nil {
		return nil, err
	}
	return handler.datasets(), nil
}

// datasetHandler fills DatasetProperties from `zfs get` text output.
type datasetHandler struct {
	store map[string]*DatasetProperties
}

// processLine implements the handler interface
func (h *datasetHandler) processLine(pool string, line []string) error {
	if len(line) != 3 || !inPool(pool, line[0]) {
		return ErrInvalidOutput
	}
	ds, ok := h.store[line[0]]
	if !ok {
		ds = &DatasetProperties{Name: line[0]}
		h.store[line[0]] = ds
	}
	return setProperty(ds, line[1], line[2])
}

// datasets returns the datasets in name order.
func (h *datasetHandler) datasets() []*DatasetProperties {
	return sortedDatasets(h.store)
}

func sortedDatasets(m map[string]*DatasetProperties) []*DatasetProperties {
	result := make([]*DatasetProperties, 0, len(m))
	for _, ds := range m {
		result = append(result, ds)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// inPool reports whether a dataset, volume or snapshot name belongs to pool.
func inPool(pool, name string) bool {
	rest, ok := strings.CutPrefix(name, pool)
	return ok && (rest == `` || rest[0] == '/' || rest[0] == '@')
}

func newDatasetsImpl(run Runner, pool string, kind DatasetKind) datasetsImpl {
	return datasetsImpl{
		run:  run,
		pool: pool,
		kind: kind,
	}
}
