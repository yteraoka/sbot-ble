package switchbot

import (
	"strings"
	"testing"
	"time"

	"tinygo.org/x/bluetooth"
)

var testAddr = bluetooth.Address{}

// fakeScan は events を順に流し、stop が閉じられるまで待つ。
func fakeScan(t *testing.T, events []advEvent) {
	t.Helper()
	orig := scanFunc
	t.Cleanup(func() { scanFunc = orig })
	scanFunc = func(stop <-chan struct{}, cb func(advEvent)) error {
		for _, ev := range events {
			cb(ev)
		}
		<-stop
		return nil
	}
}

func svcEvent(data ...byte) advEvent {
	return advEvent{Address: testAddr, ServiceData: []bluetooth.ServiceDataElement{
		{UUID: bluetooth.New16BitUUID(0xfd3d), Data: data},
	}}
}

func mfrEvent(data ...byte) advEvent {
	return advEvent{Address: testAddr, ManufacturerData: []bluetooth.ManufacturerDataElement{
		{CompanyID: CompanyID, Data: data},
	}}
}

// Manufacturer Data と Service Data が別のイベントで届いても 1 台にまとまること。
func TestScanMergesEvents(t *testing.T) {
	fakeScan(t, []advEvent{
		mfrEvent(0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x01),
		svcEvent('u', 0x00),
		{Address: testAddr, ManufacturerData: []bluetooth.ManufacturerDataElement{{CompanyID: 0x004c, Data: []byte{1}}}}, // SwitchBot 以外は無視
	})
	devs, err := Scan(ScanOptions{Timeout: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 {
		t.Fatalf("got %d devices", len(devs))
	}
	d := devs[0]
	if d.Type != 'u' || d.MAC() != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("unexpected device: type=%q mac=%s", d.Type, d.MAC())
	}
}

// OnUpdate は Filter を通るデバイスにだけ呼ばれ、Stop で無期限のスキャンが止まること。
func TestScanOnUpdateAndStop(t *testing.T) {
	fakeScan(t, []advEvent{svcEvent('T', 0, 0x64), svcEvent('T', 0, 0x63)})
	stop := make(chan struct{})
	var seen []byte
	done := make(chan error, 1)
	go func() {
		_, err := Scan(ScanOptions{
			Filter: func(d *Device) bool { return d.Type == 'T' },
			Stop:   stop,
			OnUpdate: func(d *Device) {
				seen = append(seen, d.ServiceData[2])
				if len(seen) == 2 {
					close(stop)
				}
			},
		})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Scan did not stop")
	}
	if len(seen) != 2 || seen[0] != 0x64 || seen[1] != 0x63 {
		t.Errorf("unexpected updates: %x", seen)
	}
}

func TestScanDoneStopsEarly(t *testing.T) {
	fakeScan(t, []advEvent{svcEvent('H', 0, 0)})
	start := time.Now()
	devs, err := Scan(ScanOptions{Timeout: 5 * time.Second, Done: func(d *Device) bool { return d.Type == 'H' }})
	if err != nil || len(devs) != 1 {
		t.Fatalf("devs=%d err=%v", len(devs), err)
	}
	if time.Since(start) > time.Second {
		t.Error("Done should stop the scan before the timeout")
	}
}

// DebugAll なら SwitchBot 以外のアドバタイズも書き出し、結果には含めないこと。
func TestScanDebugAll(t *testing.T) {
	other := advEvent{Address: testAddr, Name: "x", ManufacturerData: []bluetooth.ManufacturerDataElement{{CompanyID: 0x004c, Data: []byte{1, 2}}}}
	for _, all := range []bool{false, true} {
		fakeScan(t, []advEvent{other})
		var buf strings.Builder
		devs, err := Scan(ScanOptions{Timeout: 10 * time.Millisecond, Debug: &buf, DebugAll: all})
		if err != nil {
			t.Fatal(err)
		}
		if len(devs) != 0 {
			t.Errorf("all=%v: got %d devices", all, len(devs))
		}
		got := buf.String()
		want := "[debug] 受信したアドバタイズ: 全体 1 件 (1 台), SwitchBot 0 件 (0 台)\n"
		if all {
			want = `[debug] 00:00:00:00:00:00 rssi=0 name="x" other mfr[004c]=0102` + "\n" + want
		}
		if got != want {
			t.Errorf("all=%v: got %q, want %q", all, got, want)
		}
	}
}

// デバッグの集計に SwitchBot のデバイスごとの受信件数が出ること。
func TestScanDebugSummary(t *testing.T) {
	fakeScan(t, []advEvent{
		mfrEvent(0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff),
		svcEvent('T', 0x00),
		svcEvent('T', 0x00),
		{Address: testAddr}, // SwitchBot 以外
	})
	var buf strings.Builder
	if _, err := Scan(ScanOptions{Timeout: 10 * time.Millisecond, Debug: &buf}); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		"[debug] 受信したアドバタイズ: 全体 4 件 (1 台), SwitchBot 3 件 (1 台)\n",
		"[debug]   00:00:00:00:00:00 aa:bb:cc:dd:ee:ff type='T' 3 件\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
}
