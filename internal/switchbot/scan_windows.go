//go:build windows

package switchbot

// tinygo.org/x/bluetooth (v0.17.0) は Windows で Service Data を取り出さないため、
// スキャンだけ WinRT の BluetoothLEAdvertisementWatcher を直接使う。
// Service Data は Advertisement.DataSections (AD type 0x16) から読む。

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/saltosystems/winrt-go"
	"github.com/saltosystems/winrt-go/windows/devices/bluetooth/advertisement"
	"github.com/saltosystems/winrt-go/windows/foundation"
	"github.com/saltosystems/winrt-go/windows/storage/streams"
	"tinygo.org/x/bluetooth"
)

func rawScan(stop <-chan struct{}, cb func(advEvent)) error {
	watcher, err := advertisement.NewBluetoothLEAdvertisementWatcher()
	if err != nil {
		return err
	}
	defer watcher.Release()

	// SCAN_RSP (Service Data が載る) を受け取るため active scan にする。
	if err := watcher.SetScanningMode(advertisement.BluetoothLEScanningModeActive); err != nil {
		return err
	}

	receivedGUID := winrt.ParameterizedInstanceGUID(
		foundation.GUIDTypedEventHandler,
		advertisement.SignatureBluetoothLEAdvertisementWatcher,
		advertisement.SignatureBluetoothLEAdvertisementReceivedEventArgs,
	)
	handler := foundation.NewTypedEventHandler(ole.NewGUID(receivedGUID),
		func(_ *foundation.TypedEventHandler, _, arg unsafe.Pointer) {
			args := (*advertisement.BluetoothLEAdvertisementReceivedEventArgs)(arg)
			cb(eventFromArgs(args))
		})
	defer handler.Release()
	recvToken, err := watcher.AddReceived(handler)
	if err != nil {
		return err
	}
	defer func() { _ = watcher.RemoveReceived(recvToken) }()

	stoppedGUID := winrt.ParameterizedInstanceGUID(
		foundation.GUIDTypedEventHandler,
		advertisement.SignatureBluetoothLEAdvertisementWatcher,
		advertisement.SignatureBluetoothLEAdvertisementWatcherStoppedEventArgs,
	)
	stopped := make(chan struct{})
	stoppedHandler := foundation.NewTypedEventHandler(ole.NewGUID(stoppedGUID),
		func(_ *foundation.TypedEventHandler, _, _ unsafe.Pointer) { close(stopped) })
	defer stoppedHandler.Release()
	stopToken, err := watcher.AddStopped(stoppedHandler)
	if err != nil {
		return err
	}
	defer func() { _ = watcher.RemoveStopped(stopToken) }()

	if err := watcher.Start(); err != nil {
		return fmt.Errorf("start watcher: %w", err)
	}
	select {
	case <-stop:
		if err := watcher.Stop(); err != nil {
			return err
		}
		<-stopped
	case <-stopped: // Bluetooth が無効化されたなど
		return fmt.Errorf("scan stopped unexpectedly (Bluetooth がオフになっていませんか)")
	}
	return nil
}

func eventFromArgs(args *advertisement.BluetoothLEAdvertisementReceivedEventArgs) advEvent {
	raw, _ := args.GetBluetoothAddress()
	var addr bluetooth.Address
	var le [8]byte // tinygo と同じ並び (little endian)
	binary.LittleEndian.PutUint64(le[:], raw)
	copy(addr.MAC[:], le[:6])
	rssi, _ := args.GetRawSignalStrengthInDBm()
	ev := advEvent{Address: addr, RSSI: rssi}

	adv, err := args.GetAdvertisement()
	if err != nil {
		return ev
	}
	defer adv.Release()
	ev.Name, _ = adv.GetLocalName()

	sections, err := adv.GetDataSections()
	if err != nil || sections == nil {
		return ev
	}
	defer sections.Release()
	n, _ := sections.GetSize()
	for i := uint32(0); i < n; i++ {
		p, err := sections.GetAt(i)
		if err != nil || p == nil {
			continue
		}
		sec := (*advertisement.BluetoothLEAdvertisementDataSection)(p)
		typ, _ := sec.GetDataType()
		data := dataSectionBytes(sec)
		sec.Release()

		switch typ {
		case 0x16: // Service Data - 16-bit UUID
			if len(data) >= 2 {
				ev.ServiceData = append(ev.ServiceData, bluetooth.ServiceDataElement{
					UUID: bluetooth.New16BitUUID(uint16(data[0]) | uint16(data[1])<<8),
					Data: data[2:],
				})
			}
		case 0xFF: // Manufacturer Specific Data
			if len(data) >= 2 {
				ev.ManufacturerData = append(ev.ManufacturerData, bluetooth.ManufacturerDataElement{
					CompanyID: uint16(data[0]) | uint16(data[1])<<8,
					Data:      data[2:],
				})
			}
		}
	}
	return ev
}

// winrt-go には DataSection.GetData のラッパーが生成されていないので vtable を直接呼ぶ。
type dataSectionVtbl struct {
	ole.IInspectableVtbl
	GetDataType uintptr
	SetDataType uintptr
	GetData     uintptr
	SetData     uintptr
}

func dataSectionBytes(sec *advertisement.BluetoothLEAdvertisementDataSection) []byte {
	itf, err := sec.QueryInterface(ole.NewGUID(advertisement.GUIDiBluetoothLEAdvertisementDataSection))
	if err != nil {
		return nil
	}
	defer itf.Release()
	// WinRT の vtable を直接呼ぶため unsafe が必要。
	vtbl := (*dataSectionVtbl)(unsafe.Pointer(itf.RawVTable)) //nolint:gosec // G103: WinRT vtable の参照
	var buf *streams.IBuffer
	hr, _, _ := syscall.SyscallN(vtbl.GetData,
		uintptr(unsafe.Pointer(itf)),  //nolint:gosec // G103: COM の this ポインタ
		uintptr(unsafe.Pointer(&buf))) //nolint:gosec // G103: out 引数
	if hr != 0 || buf == nil {
		return nil
	}
	defer buf.Release()

	size, _ := buf.GetLength()
	if size == 0 {
		return nil
	}
	reader, err := streams.DataReaderFromBuffer(buf)
	if err != nil {
		return nil
	}
	defer reader.Release()
	data, _ := reader.ReadBytes(size)
	return data
}
