package zfs

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// PoolStatus enum contains status text. It is also the type of the health
// property: it parses the value and reports it as a code.
type PoolStatus string

const (
	// PoolOnline enum entry
	PoolOnline PoolStatus = `ONLINE`
	// PoolDegraded enum entry
	PoolDegraded PoolStatus = `DEGRADED`
	// PoolFaulted enum entry
	PoolFaulted PoolStatus = `FAULTED`
	// PoolOffline enum entry
	PoolOffline PoolStatus = `OFFLINE`
	// PoolUnavail enum entry
	PoolUnavail PoolStatus = `UNAVAIL`
	// PoolRemoved enum entry
	PoolRemoved PoolStatus = `REMOVED`
	// PoolSuspended enum entry
	PoolSuspended PoolStatus = `SUSPENDED`
)

// poolStatuses are the statuses in code order.
var poolStatuses = []PoolStatus{
	PoolOnline, PoolDegraded, PoolFaulted, PoolOffline, PoolUnavail, PoolRemoved, PoolSuspended,
}

func (s *PoolStatus) UnmarshalJSON(b []byte) error { return unmarshalValue(b, s) }

func (s *PoolStatus) UnmarshalText(b []byte) error {
	if _, ok := enum(poolStatuses, PoolStatus(b)); !ok {
		return fmt.Errorf("unknown pool health status: %s", b)
	}
	*s = PoolStatus(b)
	return nil
}

// Float64 returns the status code; ok is false when the property was not
// requested.
func (s PoolStatus) Float64() (float64, bool) { return enum(poolStatuses, s) }

func (PoolStatus) Legend() string { return legend(poolStatuses) }

// PoolProperties holds a pool's properties from `zpool get`. Only the
// requested properties are set.
type PoolProperties struct {
	Allocated     Uint64     `json:"allocated" zfs_metric:"allocated_bytes" zfs_help:"Amount of storage in bytes used within the pool."`
	Capacity      Percent    `json:"capacity" zfs_metric:"capacity_ratio" zfs_help:"Ratio of pool space used."`
	DedupRatio    Multiplier `json:"dedupratio" zfs_metric:"deduplication_ratio" zfs_help:"The ratio of deduplicated size vs undeduplicated size for data in this pool."`
	ExpandSize    Uint64     `json:"expandsize" zfs_metric:"expand_size_bytes" zfs_help:"Amount of uninitialized space within the pool or device that can be used to increase the total capacity of the pool."`
	Fragmentation Percent    `json:"fragmentation" zfs_metric:"fragmentation_ratio" zfs_help:"The fragmentation ratio of the pool."`
	Free          Uint64     `json:"free" zfs_metric:"free_bytes" zfs_help:"The amount of free space in bytes available in the pool."`
	Freeing       Uint64     `json:"freeing" zfs_metric:"freeing_bytes" zfs_help:"The amount of space in bytes remaining to be freed following the destruction of a file system or snapshot."`
	Health        PoolStatus `json:"health" zfs_metric:"health" zfs_help:"Health status code for the pool."`
	Leaked        Uint64     `json:"leaked" zfs_metric:"leaked_bytes" zfs_help:"Number of leaked bytes in the pool."`
	ReadOnly      Bool       `json:"readonly" zfs_metric:"readonly" zfs_help:"Read-only status of the pool [0: read-write, 1: read-only]."`
	Size          Uint64     `json:"size" zfs_metric:"size_bytes" zfs_help:"Total size in bytes of the storage pool."`
}

type poolImpl struct {
	run  Runner
	name string
}

func (p poolImpl) Name() string {
	return p.name
}

func (p poolImpl) Properties(props ...string) (*PoolProperties, error) {
	handler := &poolPropertiesHandler{}
	if err := execute(p.run, p.name, handler, `zpool`, `get`, `-Hpo`, `name,property,value`, strings.Join(props, `,`)); err != nil {
		return nil, err
	}
	return &handler.properties, nil
}

// poolPropertiesHandler fills PoolProperties from `zpool get` text output.
type poolPropertiesHandler struct {
	properties PoolProperties
}

// processLine implements the handler interface
func (h *poolPropertiesHandler) processLine(pool string, line []string) error {
	if len(line) != 3 || line[0] != pool {
		return ErrInvalidOutput
	}
	return setProperty(&h.properties, line[1], line[2])
}

// PoolNames returns a list of available pool names
func poolNames(run Runner) ([]string, error) {
	pools := make([]string, 0)
	err := parseOutput(run, func(out io.Reader) error {
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			pools = append(pools, scanner.Text())
		}
		return scanner.Err()
	}, `zpool`, `list`, `-Ho`, `name`)
	if err != nil {
		return nil, err
	}

	return pools, nil
}

func newPoolImpl(run Runner, name string) poolImpl {
	return poolImpl{
		run:  run,
		name: name,
	}
}
