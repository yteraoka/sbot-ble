package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testMeter(t *testing.T) *switchbot.Device {
	return &switchbot.Device{
		RSSI:             -61,
		Type:             '5',
		ServiceData:      mustHex(t, "35"+"00"+"5a"),
		ManufacturerData: mustHex(t, "aabbccddeeff"+"0000"+"05"+"97"+"2d"+"0000"+"0352"),
	}
}

func TestSensorPrinterJSON(t *testing.T) {
	var buf bytes.Buffer
	fixed := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	p := sensorPrinter{s: meterSensor, json: true, w: &buf, now: func() time.Time { return fixed }}
	p.print(testMeter(t))

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", buf.String(), err)
	}
	want := map[string]any{
		"time": "2026-12-19T09:00:00Z", "mac": "aa:bb:cc:dd:ee:ff", "rssi": -61.0,
		"model": "Meter Pro CO2", "temperature_c": 23.5, "humidity": 45.0,
		"fahrenheit_display": false, "battery": 90.0, "co2_ppm": 850.0,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %#v, want %#v", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("unexpected keys: %v", got)
	}
}

func TestSensorPrinterText(t *testing.T) {
	var buf bytes.Buffer
	p := sensorPrinter{s: meterSensor, w: &buf}
	p.print(testMeter(t))
	line := buf.String()
	for _, want := range []string{"aa:bb:cc:dd:ee:ff", `model="Meter Pro CO2"`, "temp=23.5°C", "humidity=45%", "co2=850ppm", "battery=90%"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q does not contain %q", line, want)
		}
	}

	// 値がまだ届いていない人感センサー
	buf.Reset()
	p = sensorPrinter{s: motionSensor, w: &buf}
	p.print(&switchbot.Device{Type: 's', ServiceData: mustHex(t, "73c0")})
	if !strings.Contains(buf.String(), "まだ値を受信していません") {
		t.Errorf("unexpected: %q", buf.String())
	}
}

func TestDeviceKindTypes(t *testing.T) {
	cases := []struct {
		kind deviceKind
		typ  byte
		want bool
	}{
		{plugKind, 'g', true}, {plugKind, 'J', true}, {plugKind, 'u', false},
		{meterSensor.kind, 'T', true}, {meterSensor.kind, '5', true}, {meterSensor.kind, 0x15, true}, {meterSensor.kind, 0x14, true}, {meterSensor.kind, 'S', false},
		{motionSensor.kind, 's', true}, {bulbKind, 'U', true}, {botKind, 'H', true}, {botKind, 0, false},
	}
	for _, c := range cases {
		if got := c.kind.is(&switchbot.Device{Type: c.typ}); got != c.want {
			t.Errorf("%s %q: got %v, want %v", c.kind.cmd, c.typ, got, c.want)
		}
	}
}
