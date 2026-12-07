package collector

import (
	"fmt"
	"strconv"

	"github.com/pdf/zfs_exporter/v2/zfs"
)

type poolHealthCode int

const (
	poolOnline poolHealthCode = iota
	poolDegraded
	poolFaulted
	poolOffline
	poolUnavail
	poolRemoved
	poolSuspended
)

type vdevStateCode int

// Vdev states extend the pool health codes with the states only reported for spares.
const (
	vdevAvail vdevStateCode = iota + vdevStateCode(poolSuspended) + 1
	vdevInUse
)

type scanStateCode int

const (
	scanNone scanStateCode = iota
	scanScanning
	scanFinished
	scanCanceled
	scanErrorScrubbing
)

type keystatusCode int

const (
	keystatusNone keystatusCode = iota
	keystatusAvailable
	keystatusUnavailable
)

func transformNumeric(value string) (float64, error) {
	if value == `-` || value == `none` {
		return 0, nil
	}
	return strconv.ParseFloat(value, 64)
}

func transformHealthCode(status string) (float64, error) {
	var result poolHealthCode
	switch zfs.PoolStatus(status) {
	case zfs.PoolOnline:
		result = poolOnline
	case zfs.PoolDegraded:
		result = poolDegraded
	case zfs.PoolFaulted:
		result = poolFaulted
	case zfs.PoolOffline:
		result = poolOffline
	case zfs.PoolUnavail:
		result = poolUnavail
	case zfs.PoolRemoved:
		result = poolRemoved
	case zfs.PoolSuspended:
		result = poolSuspended
	default:
		return -1, fmt.Errorf(`unknown pool heath status: %s`, status)
	}

	return float64(result), nil
}

func transformVdevState(state string) (float64, error) {
	switch zfs.VdevState(state) {
	case zfs.VdevAvail:
		return float64(vdevAvail), nil
	case zfs.VdevInUse:
		return float64(vdevInUse), nil
	}

	return transformHealthCode(state)
}

func transformScanState(state string) (float64, error) {
	var result scanStateCode
	switch zfs.ScanState(state) {
	case zfs.ScanNone:
		result = scanNone
	case zfs.ScanScanning:
		result = scanScanning
	case zfs.ScanFinished:
		result = scanFinished
	case zfs.ScanCanceled:
		result = scanCanceled
	case zfs.ScanErrorScrubbing:
		result = scanErrorScrubbing
	default:
		return -1, fmt.Errorf(`unknown scan state: %s`, state)
	}

	return float64(result), nil
}

func transformKeystatus(status string) (float64, error) {
	var result keystatusCode
	switch zfs.Keystatus(status) {
	case `-`:
		fallthrough
	case zfs.KeystatusNone:
		result = keystatusNone
	case zfs.KeystatusAvailable:
		result = keystatusAvailable
	case zfs.KeystatusUnavailable:
		result = keystatusUnavailable
	default:
		return -1, fmt.Errorf(`unknown keystatus: %s`, status)
	}

	return float64(result), nil
}

func transformBool(value string) (float64, error) {
	switch value {
	case `on`, `yes`, `enabled`, `active`:
		return 1, nil
	case `off`, `no`, `disabled`, `inactive`, `-`:
		return 0, nil
	}

	return -1, fmt.Errorf(`could not convert '%s' to bool`, value)
}

func transformPercentage(value string) (float64, error) {
	if len(value) > 0 && value[len(value)-1] == '%' {
		value = value[:len(value)-1]
	}
	v, err := transformNumeric(value)
	if err != nil {
		return -1, err
	}

	return v / 100, nil
}

func transformMultiplier(value string) (float64, error) {
	if len(value) > 0 && value[len(value)-1] == 'x' {
		value = value[:len(value)-1]
	}
	v, err := transformNumeric(value)
	if err != nil {
		return -1, err
	}
	return 1 / v, nil
}
