package bot

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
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

func TestCommands(t *testing.T) {
	crc := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte("pass")))
	cases := []struct {
		name string
		got  []byte
		want string
	}{
		// 公式ドキュメントの例
		{"press", CmdPress(""), "570100"},
		{"info", CmdInfo(""), "5702"},
		// 動作表から組み立てたもの
		{"on", CmdOn(""), "570101"},
		{"off", CmdOff(""), "570102"},
		// パスワード付き (pySwitchbot と同じ形式)
		{"press with password", CmdPress("pass"), "5711" + crc + "00"},
		{"on with password", CmdOn("pass"), "5711" + crc + "01"},
		{"info with password", CmdInfo("pass"), "5712" + crc},
	}
	for _, c := range cases {
		if !bytes.Equal(c.got, mustHex(t, c.want)) {
			t.Errorf("%s: got %x, want %s", c.name, c.got, c.want)
		}
	}
}

func TestCRC32Known(t *testing.T) {
	// CRC-32/IEEE の既知の値 ("123456789" → cbf43926) で多項式を確認する。
	if got := crc32.ChecksumIEEE([]byte("123456789")); got != 0xcbf43926 {
		t.Fatalf("crc32 = %08x", got)
	}
}

func TestParseAdv(t *testing.T) {
	// 押すモード, バッテリー 100%
	a, ok := ParseAdv(mustHex(t, "480064"))
	if !ok || a.SwitchMode || a.Encrypted || a.Battery != 100 {
		t.Errorf("unexpected: %+v ok=%v", a, ok)
	}
	// スイッチモード・OFF・パスワードあり・バッテリー 80%
	a, ok = ParseAdv(mustHex(t, "c8c050"))
	if !ok || !a.SwitchMode || a.On || !a.Encrypted || a.Battery != 80 {
		t.Errorf("unexpected: %+v ok=%v", a, ok)
	}
	// スイッチモード・ON
	a, _ = ParseAdv(mustHex(t, "488050"))
	if !a.On {
		t.Errorf("expected on: %+v", a)
	}
	if _, ok := ParseAdv(mustHex(t, "750000")); ok {
		t.Error("color bulb should not parse as bot")
	}
}

func TestParseInfoResponse(t *testing.T) {
	// 公式ドキュメントの例
	info, err := ParseInfoResponse(mustHex(t, "01642C64000000A10000004800"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Battery != 100 || info.Firmware != "4.4" || info.Strength != 100 || info.SwitchMode || info.Inverse {
		t.Errorf("unexpected: %+v", info)
	}

	// スイッチモード・反転あり
	info, err = ParseInfoResponse(mustHex(t, "01642C64000000A10011054800"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.SwitchMode || !info.Inverse || info.HoldSecs != 5 {
		t.Errorf("unexpected: %+v", info)
	}
}

func TestStatusErrors(t *testing.T) {
	if err := ParseActionResponse(mustHex(t, "01ff00")); err != nil {
		t.Errorf("press ok response: %v", err)
	}
	for _, raw := range []string{"0548c0", "07", "09", "03"} {
		if err := ParseActionResponse(mustHex(t, raw)); err == nil {
			t.Errorf("%s: expected error", raw)
		}
	}
}
