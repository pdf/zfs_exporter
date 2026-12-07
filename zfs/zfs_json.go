package zfs

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// clientJSONImpl parses the CLI's JSON output, available from OpenZFS 2.3.
type clientJSONImpl struct {
	run Runner
}

func (z clientJSONImpl) PoolNames() ([]string, error) {
	return poolNamesJSON(z.run)
}

func (z clientJSONImpl) Pool(name string) Pool {
	return newPoolJSONImpl(z.run, name)
}

func (z clientJSONImpl) Datasets(pool string, kind DatasetKind) Datasets {
	return newDatasetsJSONImpl(z.run, pool, kind)
}

func (z clientJSONImpl) HasJSON() bool {
	return true
}

// outputVersionJSON is the header on every JSON output.
type outputVersionJSON struct {
	Command   string `json:"command"`
	VersMajor int    `json:"vers_major"`
	VersMinor int    `json:"vers_minor"`
}

type headerJSON struct {
	OutputVersion outputVersionJSON `json:"output_version"`
}

func (h headerJSON) header() outputVersionJSON {
	return h.OutputVersion
}

// outputJSON is the decoded output of one command. OpenZFS versions each
// command's output separately, so each command has its own type that names
// the command and the output_version major version its layout matches. A
// minor version bump only adds fields, so any minor version is accepted.
type outputJSON interface {
	header() outputVersionJSON
	command() string
	versMajor() int
}

// propertyJSON is a single property. Without --json-int every value is a
// string, formatted exactly as the tab-separated `-p` output formats it.
type propertyJSON struct {
	Value string `json:"value"`
}

// entityJSON is a pool or dataset with its requested properties.
type entityJSON struct {
	Name       string                  `json:"name"`
	Properties map[string]propertyJSON `json:"properties"`
}

func (e entityJSON) values() map[string]string {
	props := make(map[string]string, len(e.Properties))
	for k, v := range e.Properties {
		props[k] = v.Value
	}
	return props
}

// versionJSON is the layout shared by `zpool version -j` and `zfs version -j`.
type versionJSON struct {
	headerJSON
	ZFSVersion struct {
		Userland string `json:"userland"`
		Kernel   string `json:"kernel"`
	} `json:"zfs_version"`
}

// zpoolVersionJSON is the output of `zpool version -j`.
type zpoolVersionJSON struct {
	versionJSON
}

func (zpoolVersionJSON) command() string { return `zpool version` }
func (zpoolVersionJSON) versMajor() int  { return 0 }

// zfsVersionJSON is the output of `zfs version -j`.
type zfsVersionJSON struct {
	versionJSON
}

func (zfsVersionJSON) command() string { return `zfs version` }
func (zfsVersionJSON) versMajor() int  { return 0 }

// executeJSON runs a command with JSON output and decodes it into v, checking
// that the output is for v's command and output version.
func executeJSON(run Runner, v outputJSON, cmd string, args ...string) error {
	line := strings.Join(append([]string{cmd}, args...), ` `)
	err := parseOutput(run, func(out io.Reader) error {
		if err := json.NewDecoder(out).Decode(v); err != nil {
			return fmt.Errorf("%w '%s': %w", ErrInvalidOutput, line, err)
		}
		return nil
	}, cmd, args...)
	if err != nil {
		return err
	}
	header := v.header()
	if header.Command != v.command() {
		return fmt.Errorf("%w '%s': expected output for '%s', got '%s'", ErrInvalidOutput, line, v.command(), header.Command)
	}
	if header.VersMajor != v.versMajor() {
		return fmt.Errorf("%w '%s': unsupported JSON output version %d.%d, expected major version %d", ErrInvalidOutput, line, header.VersMajor, header.VersMinor, v.versMajor())
	}
	return nil
}

// probeJSON checks that both zpool and zfs support JSON output.
func probeJSON(run Runner) error {
	if err := executeJSON(run, &zpoolVersionJSON{}, `zpool`, `version`, `-j`); err != nil {
		return err
	}
	return executeJSON(run, &zfsVersionJSON{}, `zfs`, `version`, `-j`)
}
