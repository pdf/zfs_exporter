package zfs

// PoolStatus holds a pool's status from `zpool status`. These are not ZFS
// properties, so `zpool get` does not have them.
type PoolStatus struct {
	ErrorCount JSONOnly[Uint64] `json:"error_count" zfs_metric:"error_count" zfs_help:"Number of known data errors in the pool."`
}
