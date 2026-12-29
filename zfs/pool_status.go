package zfs

import (
	"fmt"
	"maps"
	"slices"
)

// PoolStatus holds a pool's status from `zpool status`. These are not ZFS
// properties, so `zpool get` does not have them.
type PoolStatus struct {
	ErrorCount JSONOnly[Uint64] `json:"error_count" zfs_metric:"error_count" zfs_help:"Number of known data errors in the pool."`

	// Scan is the most recent scrub or resilver, nil if the pool has never had
	// one.
	Scan *ScanStatus `json:"scan_stats"`
	// Vdevs is the pool's vdev tree, keyed by the root vdev's name.
	Vdevs map[string]*VdevStatus `json:"vdevs"`
	// Dedup, Special, Logs and L2Cache are the vdevs of each allocation class.
	Dedup   map[string]*VdevStatus `json:"dedup"`
	Special map[string]*VdevStatus `json:"special"`
	Logs    map[string]*VdevStatus `json:"logs"`
	L2Cache map[string]*VdevStatus `json:"l2cache"`
	// Spares is the pool's list of hot spares. A spare in use also appears in
	// the vdev tree, where its errors are counted.
	Spares map[string]*SpareStatus `json:"spares"`
}

// AllVdevs returns every vdev in the pool's vdev trees, depth first in the
// order zpool prints them.
func (s *PoolStatus) AllVdevs() []*VdevStatus {
	var vdevs []*VdevStatus
	for _, tree := range []map[string]*VdevStatus{s.Vdevs, s.Dedup, s.Special, s.Logs, s.L2Cache} {
		vdevs = appendVdevs(vdevs, tree)
	}
	return vdevs
}

// AllSpares returns the pool's hot spares in name order.
func (s *PoolStatus) AllSpares() []*SpareStatus {
	spares := make([]*SpareStatus, 0, len(s.Spares))
	for _, name := range slices.Sorted(maps.Keys(s.Spares)) {
		spares = append(spares, s.Spares[name])
	}
	return spares
}

func appendVdevs(vdevs []*VdevStatus, tree map[string]*VdevStatus) []*VdevStatus {
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		vdevs = append(vdevs, tree[name])
		vdevs = appendVdevs(vdevs, tree[name].Vdevs)
	}
	return vdevs
}

// ScanState is the state of a pool's most recent scrub or resilver.
type ScanState string

const (
	// ScanNone enum entry
	ScanNone ScanState = `NONE`
	// ScanScanning enum entry
	ScanScanning ScanState = `SCANNING`
	// ScanFinished enum entry
	ScanFinished ScanState = `FINISHED`
	// ScanCanceled enum entry
	ScanCanceled ScanState = `CANCELED`
	// ScanErrorScrubbing enum entry
	ScanErrorScrubbing ScanState = `ERRORSCRUBBING`
)

// scanStates are the ScanState values in code order.
var scanStates = []ScanState{
	ScanNone, ScanScanning, ScanFinished, ScanCanceled, ScanErrorScrubbing,
}

func (s *ScanState) UnmarshalJSON(b []byte) error { return unmarshalValue(b, s) }

func (s *ScanState) UnmarshalText(b []byte) error {
	if _, ok := enum(scanStates, ScanState(b)); !ok {
		return fmt.Errorf("unknown scan state: %s", b)
	}
	*s = ScanState(b)
	return nil
}

func (s ScanState) Float64() (float64, bool) { return enum(scanStates, s) }

func (ScanState) Legend() string { return legend(scanStates) }

// ScanStatus is a pool's most recent scrub or resilver.
type ScanStatus struct {
	// Function is the kind of scan: SCRUB, RESILVER or ERRORSCRUB.
	Function string `json:"function"`

	State     JSONOnly[ScanState] `json:"state" zfs_metric:"scan_state" zfs_help:"State of the most recent scrub or resilver."`
	StartTime JSONOnly[Uint64]    `json:"start_time" zfs_metric:"scan_start_time_seconds" zfs_help:"Time the most recent scrub or resilver started, in seconds since the epoch."`
	EndTime   JSONOnly[Uint64]    `json:"end_time" zfs_metric:"scan_end_time_seconds" zfs_help:"Time the most recent scrub or resilver ended, in seconds since the epoch, or 0 while it is running."`
	ToExamine JSONOnly[Uint64]    `json:"to_examine" zfs_metric:"scan_to_examine_bytes" zfs_help:"Bytes the most recent scrub or resilver has to examine."`
	Examined  JSONOnly[Uint64]    `json:"examined" zfs_metric:"scan_examined_bytes" zfs_help:"Bytes the most recent scrub or resilver has examined."`
	Issued    JSONOnly[Uint64]    `json:"issued" zfs_metric:"scan_issued_bytes" zfs_help:"Bytes the most recent scrub or resilver has issued, its progress is the ratio of issued to examine."`
	Processed JSONOnly[Uint64]    `json:"processed" zfs_metric:"scan_processed_bytes" zfs_help:"Bytes repaired by the most recent scrub, or resilvered by the most recent resilver."`
	Errors    JSONOnly[Uint64]    `json:"errors" zfs_metric:"scan_errors" zfs_help:"Number of errors found by the most recent scrub or resilver."`
}

// VdevState is a vdev's state. The JSON output reports the kernel's vdev
// states, where the text output shows CANT_OPEN as UNAVAIL, and spares in the
// pool's list of spares as AVAIL or INUSE.
type VdevState string

const (
	// VdevOnline enum entry
	VdevOnline VdevState = `ONLINE`
	// VdevDegraded enum entry
	VdevDegraded VdevState = `DEGRADED`
	// VdevFaulted enum entry
	VdevFaulted VdevState = `FAULTED`
	// VdevOffline enum entry
	VdevOffline VdevState = `OFFLINE`
	// VdevCantOpen enum entry
	VdevCantOpen VdevState = `CANT_OPEN`
	// VdevRemoved enum entry
	VdevRemoved VdevState = `REMOVED`
	// VdevClosed enum entry
	VdevClosed VdevState = `CLOSED`
	// VdevUnknown enum entry
	VdevUnknown VdevState = `UNKNOWN`
	// VdevAvail enum entry
	VdevAvail VdevState = `AVAIL`
	// VdevInUse enum entry
	VdevInUse VdevState = `INUSE`
)

// vdevStates are the VdevState values in code order. The codes they share
// with PoolHealth match, with CANT_OPEN in place of UNAVAIL.
var vdevStates = []VdevState{
	VdevOnline, VdevDegraded, VdevFaulted, VdevOffline, VdevCantOpen, VdevRemoved, VdevClosed, VdevUnknown, VdevAvail, VdevInUse,
}

func (s *VdevState) UnmarshalJSON(b []byte) error { return unmarshalValue(b, s) }

func (s *VdevState) UnmarshalText(b []byte) error {
	if _, ok := enum(vdevStates, VdevState(b)); !ok {
		return fmt.Errorf("unknown vdev state: %s", b)
	}
	*s = VdevState(b)
	return nil
}

func (s VdevState) Float64() (float64, bool) { return enum(vdevStates, s) }

func (VdevState) Legend() string { return legend(vdevStates) }

// VdevStatus is a vdev in a pool's vdev tree.
type VdevStatus struct {
	Name string `json:"name"`
	// Type is the vdev type, such as root, raidz, mirror or disk.
	Type string `json:"vdev_type"`
	// Class is the allocation class: normal, special, dedup, log, l2cache or
	// spare.
	Class string `json:"class"`
	// Vdevs are the vdev's children.
	Vdevs map[string]*VdevStatus `json:"vdevs"`

	State          JSONOnly[VdevState] `json:"state" zfs_metric:"state" zfs_help:"State of the vdev."`
	ReadErrors     JSONOnly[Uint64]    `json:"read_errors" zfs_metric:"read_errors_total" zfs_kind:"counter" zfs_help:"Number of read errors on the vdev, reset by zpool clear and when the pool is imported."`
	WriteErrors    JSONOnly[Uint64]    `json:"write_errors" zfs_metric:"write_errors_total" zfs_kind:"counter" zfs_help:"Number of write errors on the vdev, reset by zpool clear and when the pool is imported."`
	ChecksumErrors JSONOnly[Uint64]    `json:"checksum_errors" zfs_metric:"checksum_errors_total" zfs_kind:"counter" zfs_help:"Number of checksum errors on the vdev, reset by zpool clear and when the pool is imported."`
	SlowIOs        JSONOnly[Uint64]    `json:"slow_ios" zfs_metric:"slow_ios_total" zfs_kind:"counter" zfs_help:"Number of slow I/Os on the leaf vdev, reset by zpool clear and when the pool is imported."`
}

// SpareStatus is a hot spare in a pool's list of spares.
type SpareStatus struct {
	Name string `json:"name"`

	State JSONOnly[VdevState] `json:"state" zfs_metric:"spare_state" zfs_help:"State of the hot spare."`
}
