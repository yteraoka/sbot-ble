//go:build !windows

package switchbot

import (
	"tinygo.org/x/bluetooth"
)

// Linux (BlueZ) / macOS ではライブラリが Service Data も返すのでそのまま使う。
func rawScan(stop <-chan struct{}, cb func(advEvent)) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-stop:
			_ = adapter.StopScan()
		case <-done:
		}
	}()
	return adapter.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
		cb(advEvent{
			Address:          r.Address,
			RSSI:             r.RSSI,
			Name:             r.LocalName(),
			ManufacturerData: r.ManufacturerData(),
			ServiceData:      r.ServiceData(),
		})
	})
}
