//go:generate go tool go.uber.org/mock/mockgen -source=zfs.go -destination=mock_zfs/mock_zfs.go -package=mock_zfs

package zfs

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// ErrInvalidOutput is returned on unparseable CLI output
var ErrInvalidOutput = errors.New(`invalid output executing command`)

// Client is the primary entrypoint
type Client interface {
	PoolNames() ([]string, error)
	Pool(name string) Pool
	Datasets(pool string, kind DatasetKind) Datasets
	// HasJSON reports whether this client uses the CLI's JSON output, which
	// needs OpenZFS 2.3 or later. Features that need JSON are unavailable
	// when it is false.
	HasJSON() bool
}

// Pool allows querying pool properties and status
type Pool interface {
	Name() string
	// Properties returns the requested properties. Each must be supported:
	// a property without a field in PoolProperties is an error.
	Properties(props ...string) (*PoolProperties, error)
	// Status returns the pool's status. It returns ErrRequiresJSON if the
	// client does not have JSON output.
	Status() (*PoolStatus, error)
}

// Datasets allows querying properties for datasets in a pool
type Datasets interface {
	Pool() string
	Kind() DatasetKind
	// Properties returns the requested properties of each dataset. Each must
	// be supported: a property without a field in DatasetProperties is an
	// error.
	Properties(props ...string) ([]*DatasetProperties, error)
}

type handler interface {
	processLine(pool string, line []string) error
}

// Runner executes ZFS CLI commands for a Client
type Runner interface {
	// Run starts the named command and returns its stdout.
	// Close waits for the command to exit, and returns an error that
	// includes its stderr if it failed.
	Run(name string, args ...string) (io.ReadCloser, error)
}

// directRunner runs the ZFS CLI found on the exporter's own PATH
type directRunner struct{}

func (directRunner) Run(name string, args ...string) (io.ReadCloser, error) {
	return startCommand(exec.Command(name, args...))
}

// commandOutput streams a running command's stdout, collecting its stderr for
// the error on Close.
type commandOutput struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	stderr bytes.Buffer
}

// startCommand starts c and returns its stdout.
func startCommand(c *exec.Cmd) (io.ReadCloser, error) {
	o := &commandOutput{cmd: c}
	var err error
	if o.stdout, err = c.StdoutPipe(); err != nil {
		return nil, err
	}
	c.Stderr = &o.stderr
	if err = c.Start(); err != nil {
		return nil, fmt.Errorf("failed to start command '%s': %w", c.String(), err)
	}
	return o, nil
}

func (o *commandOutput) Read(p []byte) (int, error) {
	return o.stdout.Read(p)
}

// Close discards any unread stdout, so that the command can exit, and waits
// for it.
func (o *commandOutput) Close() error {
	_, _ = io.Copy(io.Discard, o.stdout)
	if err := o.cmd.Wait(); err != nil {
		return fmt.Errorf("failed to execute command '%s'; output: '%s' (%w)", o.cmd.String(), strings.TrimSpace(o.stderr.String()), err)
	}
	return nil
}

// parseOutput runs a command and parses its stdout as it streams. A failed
// command's error takes precedence over parse's, since a failed command's
// output is usually empty or incomplete.
func parseOutput(run Runner, parse func(io.Reader) error, cmd string, args ...string) error {
	out, err := run.Run(cmd, args...)
	if err != nil {
		return err
	}
	parseErr := parse(out)
	if err = out.Close(); err != nil {
		return err
	}
	return parseErr
}

// NewClient instantiates a ZFS Client that runs commands with run. It uses
// JSON output when the CLI supports it, and the tab-separated text output
// otherwise.
func NewClient(run Runner) Client {
	if probeJSON(run) == nil {
		return clientJSONImpl{run: run}
	}
	return clientImpl{run: run}
}

// clientImpl parses the CLI's tab-separated text output.
type clientImpl struct {
	run Runner
}

func (z clientImpl) PoolNames() ([]string, error) {
	return poolNames(z.run)
}

func (z clientImpl) Pool(name string) Pool {
	return newPoolImpl(z.run, name)
}

func (z clientImpl) Datasets(pool string, kind DatasetKind) Datasets {
	return newDatasetsImpl(z.run, pool, kind)
}

func (z clientImpl) HasJSON() bool {
	return false
}

func execute(run Runner, pool string, h handler, cmd string, args ...string) error {
	return parseOutput(run, func(out io.Reader) error {
		r := csv.NewReader(out)
		r.Comma = '\t'
		r.LazyQuotes = true
		r.ReuseRecord = true
		r.FieldsPerRecord = 3

		for {
			line, err := r.Read()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if err = h.processLine(pool, line); err != nil {
				return err
			}
		}
	}, cmd, append(args, pool)...)
}

// New instantiates a ZFS Client that runs the CLI found on the exporter's own
// PATH, using JSON output when the CLI supports it.
func New() Client {
	return NewClient(directRunner{})
}
