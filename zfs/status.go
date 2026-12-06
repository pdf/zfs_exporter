package zfs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// VdevState enum contains the status text reported for spares, other vdevs report a PoolStatus value
type VdevState string

const (
	// VdevAvail enum entry
	VdevAvail VdevState = `AVAIL`
	// VdevInUse enum entry
	VdevInUse VdevState = `INUSE`
)

// ScanState enum contains the state text of a pool scan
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

// vdevClasses are the keys of a pool in `zpool status -j` output that hold vdev trees outside the main vdevs, in the
// order zpool prints them.
var vdevClasses = []string{`dedup`, `special`, `logs`, `l2cache`}

type statusImpl struct {
	properties map[string]string
	scan       map[string]string
	vdevs      []VdevProperties
	spares     []VdevProperties
}

func (s *statusImpl) Properties() map[string]string {
	return s.properties
}

func (s *statusImpl) ScanProperties() map[string]string {
	return s.scan
}

func (s *statusImpl) Vdevs() []VdevProperties {
	return s.vdevs
}

func (s *statusImpl) Spares() []VdevProperties {
	return s.spares
}

type vdevPropertiesImpl struct {
	name       string
	properties map[string]string
}

func (v vdevPropertiesImpl) VdevName() string {
	return v.name
}

func (v vdevPropertiesImpl) Properties() map[string]string {
	return v.properties
}

func (p poolImpl) Status() (Status, error) {
	c := p.run.command(`zpool`, `status`, `-j`, `--json-int`, p.name)
	out, err := c.Output()
	if err != nil {
		var stde []byte
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			stde = exitErr.Stderr
		}
		return nil, fmt.Errorf("failed to execute command '%s'; output: '%s' (%w)", c.String(), strings.TrimSpace(string(stde)), err)
	}

	return parseStatus(bytes.NewReader(out), p.name)
}

// parseStatus reads the `zpool status -j --json-int` output for pool from r.
func parseStatus(r io.Reader, pool string) (*statusImpl, error) {
	var out struct {
		Pools map[string]map[string]any `json:"pools"`
	}
	d := json.NewDecoder(r)
	// Numbers are kept as their literal text, GUIDs exceed the precision of float64.
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidOutput, err)
	}
	p, ok := out.Pools[pool]
	if !ok {
		return nil, fmt.Errorf("%w: pool %s missing from zpool status", ErrInvalidOutput, pool)
	}

	s := &statusImpl{
		properties: scalars(p),
		scan:       make(map[string]string),
	}
	if scan, ok := p[`scan_stats`].(map[string]any); ok {
		s.scan = scalars(scan)
	}
	s.vdevs = appendVdevs(s.vdevs, p[`vdevs`], true)
	for _, class := range vdevClasses {
		s.vdevs = appendVdevs(s.vdevs, p[class], true)
	}
	// Spares in use also appear in the vdevs tree, here they only carry their AVAIL or INUSE state.
	s.spares = appendVdevs(s.spares, p[`spares`], false)

	return s, nil
}

// appendVdevs appends each vdev in tree to vdevs in name order, and their children if recurse is set.
func appendVdevs(vdevs []VdevProperties, tree any, recurse bool) []VdevProperties {
	m, ok := tree.(map[string]any)
	if !ok {
		return vdevs
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		v, ok := m[key].(map[string]any)
		if !ok {
			continue
		}
		props := scalars(v)
		name := props[`name`]
		if name == `` {
			name = key
		}
		vdevs = append(vdevs, vdevPropertiesImpl{name: name, properties: props})
		if recurse {
			vdevs = appendVdevs(vdevs, v[`vdevs`], recurse)
		}
	}

	return vdevs
}

// scalars returns the string, number and boolean members of m as text, skipping nested objects and arrays.
func scalars(m map[string]any) map[string]string {
	result := make(map[string]string, len(m))
	for k, v := range m {
		switch v := v.(type) {
		case string:
			result[k] = v
		case json.Number:
			result[k] = v.String()
		case bool:
			result[k] = strconv.FormatBool(v)
		}
	}

	return result
}
