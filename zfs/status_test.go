package zfs

import (
	"errors"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// fakeRunner records the command it is asked for, and runs cmd in its place.
type fakeRunner struct {
	cmd  []string
	name string
	args []string
}

func (f *fakeRunner) command(name string, args ...string) *exec.Cmd {
	f.name, f.args = name, args
	return exec.Command(f.cmd[0], f.cmd[1:]...)
}

func TestPoolStatus(t *testing.T) {
	run := &fakeRunner{cmd: []string{`cat`, `testdata/status.json`}}
	status, err := newPoolImpl(run, `tank`).Status()
	if err != nil {
		t.Fatal(err)
	}

	if run.name != `zpool` || !slices.Equal(run.args, []string{`status`, `-j`, `--json-int`, `tank`}) {
		t.Errorf("ran %s %s, want zpool status -j --json-int tank", run.name, strings.Join(run.args, ` `))
	}

	props := status.Properties()
	for k, want := range map[string]string{`state`: `ONLINE`, `error_count`: `2`, `pool_guid`: `14387495729952082261`} {
		if props[k] != want {
			t.Errorf("pool property %s = %q, want %q", k, props[k], want)
		}
	}
	for _, k := range []string{`vdevs`, `scan_stats`, `spares`} {
		if _, ok := props[k]; ok {
			t.Errorf("pool property %s is an object, want it skipped", k)
		}
	}

	scan := status.ScanProperties()
	for k, want := range map[string]string{`function`: `RESILVER`, `state`: `FINISHED`, `end_time`: `1796570622`, `processed`: `8489557254144`} {
		if scan[k] != want {
			t.Errorf("scan property %s = %q, want %q", k, scan[k], want)
		}
	}

	wantVdevs := []string{`tank`, `raidz2-0`, `sda1`, `sdc1`, `spare-1`, `sdb1`, `sdz1`, `mirror-1`, `nvme0n1p2`, `nvme0n1p1`, `nvme1n1`}
	if got := vdevNames(status.Vdevs()); !slices.Equal(got, wantVdevs) {
		t.Errorf("vdevs = %v, want %v", got, wantVdevs)
	}
	sdb := status.Vdevs()[5].Properties()
	wantSdb := map[string]string{
		`name`:            `sdb1`,
		`vdev_type`:       `disk`,
		`guid`:            `1003`,
		`path`:            `/dev/sdb1`,
		`class`:           `normal`,
		`state`:           `FAULTED`,
		`aux`:             `ERR_EXCEEDED`,
		`read_errors`:     `8`,
		`write_errors`:    `0`,
		`checksum_errors`: `3`,
		`slow_ios`:        `2`,
	}
	if !maps.Equal(sdb, wantSdb) {
		t.Errorf("sdb1 properties = %v, want %v", sdb, wantSdb)
	}

	wantSpares := []string{`sdy1`, `sdz1`}
	if got := vdevNames(status.Spares()); !slices.Equal(got, wantSpares) {
		t.Errorf("spares = %v, want %v", got, wantSpares)
	}
	if state := status.Spares()[1].Properties()[`state`]; state != string(VdevInUse) {
		t.Errorf("spare sdz1 state = %q, want %q", state, VdevInUse)
	}
}

func TestPoolStatusErrors(t *testing.T) {
	testCases := []struct {
		name string
		pool string
		cmd  []string
		want string
	}{
		{
			name: `command fails`,
			pool: `tank`,
			cmd:  []string{`sh`, `-c`, `echo "invalid option 'j'" >&2; exit 2`},
			want: `output: 'invalid option 'j''`,
		},
		{
			name: `invalid json`,
			pool: `tank`,
			cmd:  []string{`echo`, `pool: tank`},
			want: ErrInvalidOutput.Error(),
		},
		{
			name: `pool missing`,
			pool: `other`,
			cmd:  []string{`cat`, `testdata/status.json`},
			want: `pool other missing`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := newPoolImpl(&fakeRunner{cmd: tc.cmd}, tc.pool).Status()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestPoolStatusNeverScanned(t *testing.T) {
	s, err := parseStatus(strings.NewReader(`{"pools":{"new":{"name":"new","state":"ONLINE","error_count":0}}}`), `new`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.ScanProperties()) != 0 || len(s.Vdevs()) != 0 || len(s.Spares()) != 0 {
		t.Errorf("got scan %v, vdevs %v, spares %v, want all empty", s.ScanProperties(), s.Vdevs(), s.Spares())
	}
}

func TestPoolStatusNoPools(t *testing.T) {
	if _, err := parseStatus(strings.NewReader(`{}`), `tank`); !errors.Is(err, ErrInvalidOutput) {
		t.Errorf("err = %v, want %v", err, ErrInvalidOutput)
	}
}

func vdevNames(vdevs []VdevProperties) []string {
	names := make([]string, len(vdevs))
	for i, v := range vdevs {
		names[i] = v.VdevName()
	}

	return names
}
