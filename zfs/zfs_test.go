package zfs_test

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/pdf/zfs_exporter/v3/zfs/mock_zfs"
	"go.uber.org/mock/gomock"
)

const (
	zpoolVersionJSON = `{"output_version":{"command":"zpool version","vers_major":0,"vers_minor":1},"zfs_version":{"userland":"zfs-2.3.0-1","kernel":"zfs-kmod-2.3.0-1"}}`
	zfsVersionJSON   = `{"output_version":{"command":"zfs version","vers_major":0,"vers_minor":1},"zfs_version":{"userland":"zfs-2.3.0-1","kernel":"zfs-kmod-2.3.0-1"}}`
)

// stdout returns out as the stdout of a command that succeeds.
func stdout(out string) io.ReadCloser {
	return io.NopCloser(strings.NewReader(out))
}

// failedOutput is the stdout of a command that writes out and then fails.
type failedOutput struct {
	io.Reader
	err error
}

func (o failedOutput) Close() error {
	return o.err
}

var errInvalidOption = errors.New(`failed to execute command; output: 'invalid option' (exit status 2)`)

// jsonClient returns a Client whose detection found JSON support.
func jsonClient(t *testing.T, r *mock_zfs.MockRunner) zfs.Client {
	t.Helper()
	r.EXPECT().Run(`zpool`, `version`, `-j`).Return(stdout(zpoolVersionJSON), nil)
	r.EXPECT().Run(`zfs`, `version`, `-j`).Return(stdout(zfsVersionJSON), nil)
	c := zfs.NewClient(r)
	if !c.HasJSON() {
		t.Fatal(`JSON support not detected`)
	}
	return c
}

// textClient returns a Client whose detection found no JSON support.
func textClient(t *testing.T, r *mock_zfs.MockRunner) zfs.Client {
	t.Helper()
	r.EXPECT().Run(`zpool`, `version`, `-j`).Return(nil, errInvalidOption)
	c := zfs.NewClient(r)
	if c.HasJSON() {
		t.Fatal(`JSON support detected`)
	}
	return c
}

type result struct {
	out string
	err error
}

func TestDetect(t *testing.T) {
	tests := map[string]struct {
		zpool, zfs *result
		json       bool
	}{
		`json`: {
			zpool: &result{out: zpoolVersionJSON},
			zfs:   &result{out: zfsVersionJSON},
			json:  true,
		},
		`zpool without -j`: {
			zpool: &result{err: errInvalidOption},
		},
		`zfs without -j`: {
			zpool: &result{out: zpoolVersionJSON},
			zfs:   &result{err: errInvalidOption},
		},
		`unsupported major version`: {
			zpool: &result{out: strings.Replace(zpoolVersionJSON, `"vers_major":0`, `"vers_major":1`, 1)},
		},
		`not json`: {
			zpool: &result{out: "zfs-2.2.0-1\nzfs-kmod-2.2.0-1\n"},
		},
		`wrong command`: {
			zpool: &result{out: zfsVersionJSON},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			r := mock_zfs.NewMockRunner(ctrl)
			r.EXPECT().Run(`zpool`, `version`, `-j`).Return(stdout(tc.zpool.out), tc.zpool.err)
			if tc.zfs != nil {
				r.EXPECT().Run(`zfs`, `version`, `-j`).Return(stdout(tc.zfs.out), tc.zfs.err)
			}
			if got := zfs.NewClient(r).HasJSON(); got != tc.json {
				t.Errorf("HasJSON() = %v, want %v", got, tc.json)
			}
		})
	}
}

// both runs check against the text and JSON clients, each answering its
// command with its output.
func both(t *testing.T, textArgs []any, textOut string, jsonArgs []any, jsonOut string, check func(t *testing.T, c zfs.Client)) {
	t.Helper()
	t.Run(`text`, func(t *testing.T) {
		r := mock_zfs.NewMockRunner(gomock.NewController(t))
		c := textClient(t, r)
		r.EXPECT().Run(textArgs[0], textArgs[1:]...).Return(stdout(textOut), nil)
		check(t, c)
	})
	t.Run(`json`, func(t *testing.T) {
		r := mock_zfs.NewMockRunner(gomock.NewController(t))
		c := jsonClient(t, r)
		r.EXPECT().Run(jsonArgs[0], jsonArgs[1:]...).Return(stdout(jsonOut), nil)
		check(t, c)
	})
}

func TestPoolNames(t *testing.T) {
	both(t,
		[]any{`zpool`, `list`, `-Ho`, `name`},
		"backup\ntank\n",
		[]any{`zpool`, `list`, `-j`, `-o`, `name`},
		`{"output_version":{"command":"zpool list","vers_major":0,"vers_minor":1},"pools":{"tank":{"name":"tank","type":"POOL","state":"ONLINE","pool_guid":"1","txg":"2","spa_version":"5000","zpl_version":"5","properties":{}},"backup":{"name":"backup","type":"POOL","state":"ONLINE","pool_guid":"3","txg":"4","spa_version":"5000","zpl_version":"5","properties":{}}}}`,
		func(t *testing.T, c zfs.Client) {
			got, err := c.PoolNames()
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{`backup`, `tank`}; !reflect.DeepEqual(got, want) {
				t.Errorf("PoolNames() = %v, want %v", got, want)
			}
		})
}

const poolGetJSON = `{"output_version":{"command":"zpool get","vers_major":0,"vers_minor":1},"pools":{"tank":{"name":"tank","type":"POOL","state":"ONLINE","pool_guid":"1","txg":"2","spa_version":"5000","zpl_version":"5","properties":{"health":{"value":"ONLINE","source":{"type":"NONE","data":"-"}},"size":{"value":"996432412672","source":{"type":"NONE","data":"-"}},"dedupratio":{"value":"1.00","source":{"type":"NONE","data":"-"}}}}}}`

func TestPoolProperties(t *testing.T) {
	both(t,
		[]any{`zpool`, `get`, `-Hpo`, `name,property,value`, `health,size,dedupratio`, `tank`},
		"tank\thealth\tONLINE\ntank\tsize\t996432412672\ntank\tdedupratio\t1.00\n",
		[]any{`zpool`, `get`, `-jp`, `health,size,dedupratio`, `tank`},
		poolGetJSON,
		func(t *testing.T, c zfs.Client) {
			got, err := c.Pool(`tank`).Properties(`health`, `size`, `dedupratio`)
			if err != nil {
				t.Fatal(err)
			}
			want := &zfs.PoolProperties{
				Health:     zfs.PoolOnline,
				Size:       zfs.Uint64{Value: 996432412672, Set: true},
				DedupRatio: zfs.Multiplier{Value: 1, Set: true},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Properties() = %+v, want %+v", got, want)
			}
		})
}

func TestPoolPropertiesJSONErrors(t *testing.T) {
	errNoPool := errors.New(`cannot open 'tank': no such pool`)
	tests := map[string]struct {
		result
		invalid bool
	}{
		`other pool`: {
			result:  result{out: strings.ReplaceAll(poolGetJSON, `tank`, `backup`)},
			invalid: true,
		},
		`wrong command`: {
			result:  result{out: strings.Replace(poolGetJSON, `zpool get`, `zpool list`, 1)},
			invalid: true,
		},
		`unsupported major version`: {
			result:  result{out: strings.Replace(poolGetJSON, `"vers_major":0,"vers_minor":1`, `"vers_major":1,"vers_minor":0`, 1)},
			invalid: true,
		},
		`truncated`: {
			result:  result{out: poolGetJSON[:40]},
			invalid: true,
		},
		`command fails`: {
			result: result{err: errNoPool},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			r := mock_zfs.NewMockRunner(gomock.NewController(t))
			c := jsonClient(t, r)
			r.EXPECT().Run(`zpool`, `get`, `-jp`, `health`, `tank`).Return(stdout(tc.out), tc.err)

			_, err := c.Pool(`tank`).Properties(`health`)
			if err == nil {
				t.Fatal(`expected an error`)
			}
			if got := errors.Is(err, zfs.ErrInvalidOutput); got != tc.invalid {
				t.Errorf("errors.Is(%v, ErrInvalidOutput) = %v, want %v", err, got, tc.invalid)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Errorf("error %v does not wrap %v", err, tc.err)
			}
		})
	}
}

const datasetGetJSON = `{"output_version":{"command":"zfs get","vers_major":0,"vers_minor":1},"datasets":{"tank":{"name":"tank","type":"FILESYSTEM","pool":"tank","createtxg":"1","properties":{"used":{"value":"1024","source":{"type":"NONE","data":"-"}},"keystatus":{"value":"-","source":{"type":"NONE","data":"-"}}}},"tank/home":{"name":"tank/home","type":"FILESYSTEM","pool":"tank","createtxg":"6","properties":{"used":{"value":"512","source":{"type":"NONE","data":"-"}},"keystatus":{"value":"available","source":{"type":"NONE","data":"-"}}}}}}`

func used(name string, v uint64) *zfs.DatasetProperties {
	return &zfs.DatasetProperties{Name: name, Used: zfs.Uint64{Value: v, Set: true}}
}

func TestDatasetProperties(t *testing.T) {
	both(t,
		[]any{`zfs`, `get`, `-Hprt`, `filesystem`, `-o`, `name,property,value`, `used,keystatus`, `tank`},
		"tank\tused\t1024\ntank\tkeystatus\t-\ntank/home\tused\t512\ntank/home\tkeystatus\tavailable\n",
		[]any{`zfs`, `get`, `-jpr`, `-t`, `filesystem`, `used,keystatus`, `tank`},
		datasetGetJSON,
		func(t *testing.T, c zfs.Client) {
			ds, err := c.Datasets(`tank`, zfs.DatasetFilesystem).Properties(`used`, `keystatus`)
			if err != nil {
				t.Fatal(err)
			}
			tank, home := used(`tank`, 1024), used(`tank/home`, 512)
			tank.Keystatus, home.Keystatus = zfs.KeystatusNone, zfs.KeystatusAvailable
			if want := []*zfs.DatasetProperties{tank, home}; !reflect.DeepEqual(ds, want) {
				t.Errorf("Properties() = %+v, want %+v", ds, want)
			}
		})
}

func TestDatasetPropertiesJSONSnapshots(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zfs`, `get`, `-jpr`, `-t`, `snapshot`, `used`, `tank`).Return(stdout(`{"output_version":{"command":"zfs get","vers_major":0,"vers_minor":1},"datasets":{"tank@daily":{"name":"tank@daily","type":"SNAPSHOT","pool":"tank","createtxg":"10","dataset":"tank","snapshot_name":"daily","properties":{"used":{"value":"0","source":{"type":"NONE","data":"-"}}}},"tank/home@daily":{"name":"tank/home@daily","type":"SNAPSHOT","pool":"tank","createtxg":"11","dataset":"tank/home","snapshot_name":"daily","properties":{"used":{"value":"4096","source":{"type":"NONE","data":"-"}}}}}}`), nil)

	ds, err := c.Datasets(`tank`, zfs.DatasetSnapshot).Properties(`used`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []*zfs.DatasetProperties{used(`tank/home@daily`, 4096), used(`tank@daily`, 0)}; !reflect.DeepEqual(ds, want) {
		t.Errorf("Properties() = %+v, want %+v", ds, want)
	}
}

func TestPoolPropertiesJSONMinorVersion(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	out := strings.Replace(poolGetJSON, `"vers_minor":1`, `"vers_minor":7`, 1)
	r.EXPECT().Run(`zpool`, `get`, `-jp`, `health`, `tank`).Return(stdout(out), nil)

	if _, err := c.Pool(`tank`).Properties(`health`); err != nil {
		t.Errorf("Properties() error = %v, want none for a newer minor version", err)
	}
}

func TestDatasetPropertiesJSONEmpty(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zfs`, `get`, `-jpr`, `-t`, `volume`, `used`, `tank`).Return(stdout(`{"output_version":{"command":"zfs get","vers_major":0,"vers_minor":1},"datasets":{}}`), nil)

	ds, err := c.Datasets(`tank`, zfs.DatasetVolume).Properties(`used`)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 {
		t.Errorf("Properties() = %v, want none", ds)
	}
}

func TestDatasetPropertiesJSONOtherPool(t *testing.T) {
	for _, name := range []string{`tanker/home`, `backup/tank`, `tank_old@snap`} {
		t.Run(name, func(t *testing.T) {
			r := mock_zfs.NewMockRunner(gomock.NewController(t))
			c := jsonClient(t, r)
			out := strings.ReplaceAll(datasetGetJSON, `"tank/home"`, `"`+name+`"`)
			r.EXPECT().Run(`zfs`, `get`, `-jpr`, `-t`, `filesystem`, `used`, `tank`).Return(stdout(out), nil)

			if _, err := c.Datasets(`tank`, zfs.DatasetFilesystem).Properties(`used`); !errors.Is(err, zfs.ErrInvalidOutput) {
				t.Errorf("Properties() error = %v, want ErrInvalidOutput", err)
			}
		})
	}
}

func TestDatasetPropertiesJSONUnsupportedMajor(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	out := strings.Replace(datasetGetJSON, `"vers_major":0`, `"vers_major":1`, 1)
	r.EXPECT().Run(`zfs`, `get`, `-jpr`, `-t`, `filesystem`, `used`, `tank`).Return(stdout(out), nil)

	_, err := c.Datasets(`tank`, zfs.DatasetFilesystem).Properties(`used`)
	if !errors.Is(err, zfs.ErrInvalidOutput) || !strings.Contains(err.Error(), `version 1.1`) {
		t.Errorf("Properties() error = %v, want ErrInvalidOutput for version 1.1", err)
	}
}

func TestCommandFailsAfterOutput(t *testing.T) {
	errFailed := errors.New(`failed to execute command; output: 'I/O error' (exit status 1)`)
	text := "tank\tused\t1024\n"
	json := datasetGetJSON
	for name, tc := range map[string]struct {
		client func(*testing.T, *mock_zfs.MockRunner) zfs.Client
		args   []any
		out    string
	}{
		`text`: {
			client: textClient,
			args:   []any{`zfs`, `get`, `-Hprt`, `filesystem`, `-o`, `name,property,value`, `used`, `tank`},
			out:    text,
		},
		`json`: {
			client: jsonClient,
			args:   []any{`zfs`, `get`, `-jpr`, `-t`, `filesystem`, `used`, `tank`},
			out:    json,
		},
		`json truncated`: {
			client: jsonClient,
			args:   []any{`zfs`, `get`, `-jpr`, `-t`, `filesystem`, `used`, `tank`},
			out:    json[:40],
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := mock_zfs.NewMockRunner(gomock.NewController(t))
			c := tc.client(t, r)
			r.EXPECT().Run(tc.args[0], tc.args[1:]...).Return(failedOutput{Reader: strings.NewReader(tc.out), err: errFailed}, nil)

			_, err := c.Datasets(`tank`, zfs.DatasetFilesystem).Properties(`used`)
			if !errors.Is(err, errFailed) {
				t.Errorf("Properties() error = %v, want the command's error", err)
			}
		})
	}
}

func TestCommandFailsToStart(t *testing.T) {
	errStart := errors.New(`failed to start command 'zpool list -Ho name': executable file not found in $PATH`)
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := textClient(t, r)
	r.EXPECT().Run(`zpool`, `list`, `-Ho`, `name`).Return(nil, errStart)

	if _, err := c.PoolNames(); !errors.Is(err, errStart) {
		t.Errorf("PoolNames() error = %v, want %v", err, errStart)
	}
}

func TestUnsetProperties(t *testing.T) {
	both(t,
		[]any{`zfs`, `get`, `-Hprt`, `snapshot`, `-o`, `name,property,value`, `logicalused,snapshot_limit,used`, `tank`},
		"tank@daily\tlogicalused\t-\ntank@daily\tsnapshot_limit\tnone\ntank@daily\tused\t0\n",
		[]any{`zfs`, `get`, `-jpr`, `-t`, `snapshot`, `logicalused,snapshot_limit,used`, `tank`},
		`{"output_version":{"command":"zfs get","vers_major":0,"vers_minor":1},"datasets":{"tank@daily":{"name":"tank@daily","type":"SNAPSHOT","pool":"tank","createtxg":"10","dataset":"tank","snapshot_name":"daily","properties":{"logicalused":{"value":"-","source":{"type":"NONE","data":"-"}},"snapshot_limit":{"value":"none","source":{"type":"DEFAULT","data":"-"}},"used":{"value":"0","source":{"type":"NONE","data":"-"}}}}}}`,
		func(t *testing.T, c zfs.Client) {
			ds, err := c.Datasets(`tank`, zfs.DatasetSnapshot).Properties(`logicalused`, `snapshot_limit`, `used`)
			if err != nil {
				t.Fatal(err)
			}
			if want := []*zfs.DatasetProperties{used(`tank@daily`, 0)}; !reflect.DeepEqual(ds, want) {
				t.Errorf("Properties() = %+v, want %+v: unset values stay unset", ds, want)
			}
		})
}

func TestUnsupportedPropertyText(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := textClient(t, r)
	r.EXPECT().Run(`zpool`, `get`, `-Hpo`, `name,property,value`, `compression`, `tank`).Return(stdout("tank\tcompression\toff\n"), nil)

	if _, err := c.Pool(`tank`).Properties(`compression`); !errors.Is(err, zfs.ErrUnsupportedProperty) {
		t.Errorf("Properties() error = %v, want ErrUnsupportedProperty", err)
	}
}

func TestInvalidValue(t *testing.T) {
	both(t,
		[]any{`zpool`, `get`, `-Hpo`, `name,property,value`, `health`, `tank`},
		"tank\thealth\tBROKEN\n",
		[]any{`zpool`, `get`, `-jp`, `health`, `tank`},
		strings.Replace(poolGetJSON, `"ONLINE","source"`, `"BROKEN","source"`, 1),
		func(t *testing.T, c zfs.Client) {
			if _, err := c.Pool(`tank`).Properties(`health`); err == nil || !strings.Contains(err.Error(), `BROKEN`) {
				t.Errorf("Properties() error = %v, want the unknown status", err)
			}
		})
}

const poolStatusJSON = `{"output_version":{"command":"zpool status","vers_major":0,"vers_minor":1},"pools":{"tank":{"name":"tank","state":"ONLINE","pool_guid":"1","txg":"2","spa_version":"5000","zpl_version":"5","vdevs":{},"error_count":"3"}}}`

func TestPoolStatus(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zpool`, `status`, `-jp`, `tank`).Return(stdout(poolStatusJSON), nil)

	got, err := c.Pool(`tank`).Status()
	if err != nil {
		t.Fatal(err)
	}
	want := &zfs.PoolStatus{ErrorCount: zfs.JSONOnly[zfs.Uint64]{Value: zfs.Uint64{Value: 3, Set: true}}, Vdevs: map[string]*zfs.VdevStatus{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Status() = %+v, want %+v", got, want)
	}
}

func TestPoolStatusOtherPool(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zpool`, `status`, `-jp`, `tank`).Return(stdout(strings.ReplaceAll(poolStatusJSON, `"tank"`, `"backup"`)), nil)

	if _, err := c.Pool(`tank`).Status(); !errors.Is(err, zfs.ErrInvalidOutput) {
		t.Errorf("Status() error = %v, want ErrInvalidOutput", err)
	}
}

func TestPoolStatusText(t *testing.T) {
	c := textClient(t, mock_zfs.NewMockRunner(gomock.NewController(t)))

	if _, err := c.Pool(`tank`).Status(); !errors.Is(err, zfs.ErrRequiresJSON) {
		t.Errorf("Status() error = %v, want ErrRequiresJSON", err)
	}
}
