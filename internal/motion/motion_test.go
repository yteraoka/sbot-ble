package motion

import (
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

func TestParse(t *testing.T) {
	// 's', テスト済み+動きあり, 電池 90%, 最後の検知から 0x0102 秒,
	// [5]=0b0010_0110: LED 有効, 距離=中, 明るい
	st, ok := Parse(mustHex(t, "73"+"c0"+"5a"+"0102"+"26"))
	if !ok {
		t.Fatal("parse failed")
	}
	want := State{Motion: true, SinceLastMotionSec: 258, Light: "bright", Distance: "middle", Battery: 90, LED: true}
	if st != want {
		t.Errorf("got %+v, want %+v", st, want)
	}
}

func TestParseSinceHighBit(t *testing.T) {
	// [5] bit7 は秒数の bit16。動きなし、暗い、距離=長
	st, _ := Parse(mustHex(t, "73"+"80"+"64"+"0000"+"81"))
	if st.Motion || st.SinceLastMotionSec != 65536 || st.Light != "dark" || st.Distance != "long" {
		t.Errorf("unexpected: %+v", st)
	}
}

func TestKeyIgnoresElapsedTime(t *testing.T) {
	a, _ := Parse(mustHex(t, "73"+"00"+"64"+"0010"+"02"))
	b, _ := Parse(mustHex(t, "73"+"00"+"64"+"0020"+"02"))
	if a.Key() != b.Key() {
		t.Errorf("key should not depend on elapsed time: %q vs %q", a.Key(), b.Key())
	}
	c, _ := Parse(mustHex(t, "73"+"40"+"64"+"0000"+"02"))
	if a.Key() == c.Key() {
		t.Error("key should change when motion changes")
	}
}

func TestFormatDuration(t *testing.T) {
	for sec, want := range map[int]string{5: "5s", 125: "2m05s", 3725: "1h02m"} {
		if got := formatDuration(sec); got != want {
			t.Errorf("%d: got %q, want %q", sec, got, want)
		}
	}
}

func TestParseTooShort(t *testing.T) {
	if _, ok := Parse(mustHex(t, "73c05a")); ok {
		t.Error("expected failure")
	}
}
