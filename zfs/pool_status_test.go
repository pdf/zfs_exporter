package zfs_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/pdf/zfs_exporter/v3/zfs"
	"github.com/pdf/zfs_exporter/v3/zfs/mock_zfs"
	"go.uber.org/mock/gomock"
)

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(`testdata/` + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func value(v uint64) zfs.JSONOnly[zfs.Uint64] {
	return zfs.JSONOnly[zfs.Uint64]{Value: zfs.Uint64{Value: v, Set: true}}
}

func state(s zfs.VdevState) zfs.JSONOnly[zfs.VdevState] {
	return zfs.JSONOnly[zfs.VdevState]{Value: s}
}

func TestPoolStatusVdevs(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zpool`, `status`, `-jp`, `tank`).Return(stdout(readTestdata(t, `pool_status.json`)), nil)

	status, err := c.Pool(`tank`).Status()
	if err != nil {
		t.Fatal(err)
	}

	if status.ErrorCount != value(2) {
		t.Errorf("ErrorCount = %+v, want 2", status.ErrorCount)
	}

	wantScan := &zfs.ScanStatus{
		Function:  `RESILVER`,
		State:     zfs.JSONOnly[zfs.ScanState]{Value: zfs.ScanFinished},
		StartTime: value(1796510178),
		EndTime:   value(1796570622),
		ToExamine: value(50892671647744),
		Examined:  value(50892673380352),
		Issued:    value(50850087665664),
		Processed: value(8489557254144),
		Errors:    value(0),
	}
	if !reflect.DeepEqual(status.Scan, wantScan) {
		t.Errorf("Scan = %+v, want %+v", status.Scan, wantScan)
	}

	var got []string
	for _, v := range status.AllVdevs() {
		got = append(got, strings.Join([]string{v.Name, v.Type, v.Class, string(v.State.Value)}, ` `))
	}
	want := []string{
		`tank root normal DEGRADED`,
		`raidz2-0 raidz normal DEGRADED`,
		`sda1 disk normal ONLINE`,
		`sdc1 disk normal CANT_OPEN`,
		`spare-1 spare normal DEGRADED`,
		`sdb1 disk normal FAULTED`,
		`sdz1 disk spare ONLINE`,
		`mirror-1 mirror special ONLINE`,
		`nvme0n1p2 disk special ONLINE`,
		`nvme0n1p1 disk log ONLINE`,
		`nvme1n1 disk l2cache ONLINE`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AllVdevs() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	faulted := status.AllVdevs()[5]
	if faulted.ReadErrors != value(8) || faulted.WriteErrors != value(0) || faulted.ChecksumErrors != value(3) || faulted.SlowIOs != value(2) {
		t.Errorf("sdb1 errors = %+v", faulted)
	}
	if mirror := status.AllVdevs()[7]; mirror.SlowIOs.Value.Set {
		t.Errorf("mirror-1 slow_ios = %+v, want unset, ZFS only reports it for leaves", mirror.SlowIOs)
	}

	wantSpares := []*zfs.SpareStatus{
		{Name: `sdy1`, State: state(zfs.VdevAvail)},
		{Name: `sdz1`, State: state(zfs.VdevInUse)},
	}
	if spares := status.AllSpares(); !reflect.DeepEqual(spares, wantSpares) {
		t.Errorf("AllSpares() = %+v, want %+v", spares, wantSpares)
	}
}

func TestPoolStatusNeverScanned(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	r.EXPECT().Run(`zpool`, `status`, `-jp`, `tank`).Return(stdout(poolStatusJSON), nil)

	status, err := c.Pool(`tank`).Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Scan != nil || len(status.AllVdevs()) != 0 || len(status.AllSpares()) != 0 {
		t.Errorf("Status() = %+v, want no scan, vdevs or spares", status)
	}
}

func TestPoolStatusUnknownVdevState(t *testing.T) {
	r := mock_zfs.NewMockRunner(gomock.NewController(t))
	c := jsonClient(t, r)
	out := strings.Replace(readTestdata(t, `pool_status.json`), `"CANT_OPEN"`, `"BROKEN"`, 1)
	r.EXPECT().Run(`zpool`, `status`, `-jp`, `tank`).Return(stdout(out), nil)

	if _, err := c.Pool(`tank`).Status(); err == nil || !strings.Contains(err.Error(), `BROKEN`) {
		t.Errorf("Status() error = %v, want the unknown state", err)
	}
}
