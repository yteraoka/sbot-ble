package bulb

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
		{"on", CmdOn, "570f470101"},
		{"off", CmdOff, "570f470102"},
		{"toggle", CmdToggle, "570f470103"},
		{"brightness 32", CmdBrightness(0x20), "570f47011420"},
		{"blue 50%", CmdColor(0x32, 0, 0, 0xff), "570f470112320000ff"},
		{"query", CmdQuery, "570f4801"},
		{"temp 4000K 80%", CmdColorTemp(80, 4000), "570f470113500fa0"},
		{"temp clamp", CmdColorTemp(100, 9999), "570f470113641964"},
		{"brightness clamp", CmdBrightness(150), "570f47011464"},
	}
	for _, c := range cases {
		if !bytes.Equal(c.got, mustHex(t, c.want)) {
			t.Errorf("%s: got %x, want %s", c.name, c.got, c.want)
		}
	}
}

// 公式ドキュメント記載の応答例を解析できること。
func TestParseResponse(t *testing.T) {
	st, err := ParseResponse(mustHex(t, "0180320000FF0000FFFF02"))
	if err != nil {
		t.Fatal(err)
	}
	if !st.On || st.Brightness != 50 || st.R != 0 || st.G != 0 || st.B != 0xff || st.Mode != "color" {
		t.Errorf("unexpected state: %+v", st)
	}

	st, err = ParseResponse(mustHex(t, "010032FF00000000FFFF02"))
	if err != nil {
		t.Fatal(err)
	}
	if st.On {
		t.Errorf("expected off: %+v", st)
	}

	if _, err := ParseResponse([]byte{0x05}); err == nil {
		t.Error("expected error for non-OK status")
	}
	if _, err := ParseResponse([]byte{0x01, 0x80}); err == nil {
		t.Error("expected error for short response")
	}
}

func TestParseAdv(t *testing.T) {
	// MAC 01:02:03:04:05:06, seq 7, on + 64%, color mode
	adv, ok := ParseAdv(mustHex(t, "010203040506"+"07"+"c0"+"22"+"00"+"00"))
	if !ok {
		t.Fatal("parse failed")
	}
	if adv.Seq != 7 || !adv.On || adv.Brightness != 64 || adv.Mode != "color" {
		t.Errorf("unexpected: %+v", adv)
	}
	if _, ok := ParseAdv([]byte{1, 2}); ok {
		t.Error("expected failure for short data")
	}
}
