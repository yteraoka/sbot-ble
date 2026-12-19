package plug

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// 公式ドキュメント記載のリクエスト例と一致すること。
func TestCommands(t *testing.T) {
	cases := []struct {
		name string
		got  []byte
		want string
	}{
		{"on", CmdOn, "570f50010180"},
		{"off", CmdOff, "570f50010100"},
		{"status", CmdStatus, "570f5101"},
		{"toggle", CmdToggle, "570f50010280"},
	}
	for _, c := range cases {
		if !bytes.Equal(c.got, mustHex(t, c.want)) {
			t.Errorf("%s: got %x, want %s", c.name, c.got, c.want)
		}
	}
}

func TestParseResponse(t *testing.T) {
	// 公式ドキュメントの例
	on, err := ParseResponse(mustHex(t, "0180"))
	if err != nil || !on {
		t.Errorf("0180: on=%v err=%v", on, err)
	}
	on, err = ParseResponse(mustHex(t, "0100"))
	if err != nil || on {
		t.Errorf("0100: on=%v err=%v", on, err)
	}
	if _, err := ParseResponse(mustHex(t, "05")); err == nil {
		t.Error("expected error for non-OK status")
	}
	if _, err := ParseResponse(mustHex(t, "01")); err == nil {
		t.Error("expected error for short response")
	}
}

func TestParseAdv(t *testing.T) {
	// MAC, seq=1, ON, timer あり, RSSI 0x3c (=-60), 過負荷なし, 電力 0x04d2 (=1234 → 123.4W)
	a, ok := ParseAdv(mustHex(t, "010203040506"+"01"+"80"+"02"+"3c"+"04d2"))
	if !ok {
		t.Fatal("parse failed")
	}
	if !a.On || !a.Timer || a.Delay || a.Overload || a.PowerW != 123.4 || a.WiFiRSSI != -60 {
		t.Errorf("unexpected: %+v", a)
	}
	// OFF, 過負荷ビット付き。過負荷ビットは電力に含めない。
	a, _ = ParseAdv(mustHex(t, "010203040506"+"01"+"00"+"00"+"3c"+"8001"))
	if a.On || !a.Overload || a.PowerW != 0.1 {
		t.Errorf("unexpected: %+v", a)
	}
	if _, ok := ParseAdv(mustHex(t, "0102030405060180")); ok {
		t.Error("expected failure for short data")
	}
}
