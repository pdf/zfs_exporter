package zfs

import (
	"sort"
	"strings"
)

// poolsJSON is the layout shared by `zpool list -j` and `zpool get -j`.
type poolsJSON struct {
	headerJSON
	Pools map[string]struct {
		Name       string         `json:"name"`
		Properties PoolProperties `json:"properties"`
	} `json:"pools"`
}

// poolListJSON is the output of `zpool list -j`.
type poolListJSON struct {
	poolsJSON
}

func (poolListJSON) command() string { return `zpool list` }
func (poolListJSON) versMajor() int  { return 0 }

// poolGetJSON is the output of `zpool get -j`.
type poolGetJSON struct {
	poolsJSON
}

func (poolGetJSON) command() string { return `zpool get` }
func (poolGetJSON) versMajor() int  { return 0 }

// poolStatusJSON is the output of `zpool status -j`.
type poolStatusJSON struct {
	headerJSON
	Pools map[string]struct {
		Name string `json:"name"`
		PoolStatus
	} `json:"pools"`
}

func (poolStatusJSON) command() string { return `zpool status` }
func (poolStatusJSON) versMajor() int  { return 0 }

type poolJSONImpl struct {
	run  Runner
	name string
}

func (p poolJSONImpl) Name() string {
	return p.name
}

func (p poolJSONImpl) Status() (*PoolStatus, error) {
	var v poolStatusJSON
	if err := executeJSON(p.run, &v, `zpool`, `status`, `-jp`, p.name); err != nil {
		return nil, err
	}
	pool, ok := v.Pools[p.name]
	if !ok || len(v.Pools) != 1 || pool.Name != p.name {
		return nil, ErrInvalidOutput
	}
	return &pool.PoolStatus, nil
}

func (p poolJSONImpl) Properties(props ...string) (*PoolProperties, error) {
	var v poolGetJSON
	if err := executeJSON(p.run, &v, `zpool`, `get`, `-jp`, strings.Join(props, `,`), p.name); err != nil {
		return nil, err
	}
	pool, ok := v.Pools[p.name]
	if !ok || len(v.Pools) != 1 || pool.Name != p.name {
		return nil, ErrInvalidOutput
	}
	return &pool.Properties, nil
}

// poolNamesJSON returns a list of available pool names
func poolNamesJSON(run Runner) ([]string, error) {
	var v poolListJSON
	if err := executeJSON(run, &v, `zpool`, `list`, `-j`, `-o`, `name`); err != nil {
		return nil, err
	}
	pools := make([]string, 0, len(v.Pools))
	for key, pool := range v.Pools {
		if pool.Name != key {
			return nil, ErrInvalidOutput
		}
		pools = append(pools, pool.Name)
	}
	sort.Strings(pools)
	return pools, nil
}

func newPoolJSONImpl(run Runner, name string) poolJSONImpl {
	return poolJSONImpl{
		run:  run,
		name: name,
	}
}
