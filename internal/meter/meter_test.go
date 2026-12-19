package meter

import (
	"encoding/hex"
	"math"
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

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestParseServiceData(t *testing.T) {
	// 'T', group なし, 電池 100%, 小数 5, +23, ℃ 表示, 湿度 45%
	r, ok := Parse('T', mustHex(t, "54"+"00"+"64"+"05"+"97"+"2d"), nil)
	if !ok {
		t.Fatal("parse failed")
	}
	if !near(r.TemperatureC, 23.5) || r.Humidity != 45 || r.Battery != 100 || r.Fahrenheit || r.CO2 != 0 {
		t.Errorf("unexpected: %+v", r)
	}
}

func TestParseNegativeAndFahrenheit(t *testing.T) {
	// 小数 3, 符号ビット 0 (負), 整数 4 → -4.3℃, ℉ 表示, 湿度 80%
	r, _ := Parse('i', mustHex(t, "69"+"00"+"32"+"03"+"04"+"d0"), nil)
	if !near(r.TemperatureC, -4.3) || !r.Fahrenheit || r.Humidity != 80 {
		t.Errorf("unexpected: %+v", r)
	}
	if !near(r.TemperatureF(), -4.3*9/5+32) {
		t.Errorf("F: %v", r.TemperatureF())
	}
}

// 公式ドキュメントの防水温湿度計 (WoSensorTHO) のアドバタイズ例。
// Manufacturer Data: 6909 XXXXXXXXXXXX 36 03 02 96 37 00 (先頭 2 バイトが company ID)
// Service Data:      3DFD 77 00 64 (先頭 2 バイトが UUID)
func TestParseOutdoorDocExample(t *testing.T) {
	mfr := mustHex(t, "aabbccddeeff"+"3603"+"02"+"96"+"37"+"00")
	svc := mustHex(t, "770064")
	r, ok := Parse('w', svc, mfr)
	if !ok {
		t.Fatal("parse failed")
	}
	if !near(r.TemperatureC, 22.2) || r.Humidity != 55 || r.Battery != 100 {
		t.Errorf("unexpected: %+v", r)
	}
}

func TestManufacturerDataPreferred(t *testing.T) {
	// Service Data は 20.0℃、Manufacturer Data は 25.1℃ → Manufacturer Data を使う
	svc := mustHex(t, "54"+"00"+"50"+"00"+"94"+"32")
	mfr := mustHex(t, "aabbccddeeff"+"0000"+"01"+"99"+"28")
	r, _ := Parse('T', svc, mfr)
	if !near(r.TemperatureC, 25.1) || r.Humidity != 40 || r.Battery != 80 {
		t.Errorf("unexpected: %+v", r)
	}
}

func TestParseCO2(t *testing.T) {
	mfr := mustHex(t, "aabbccddeeff"+"0000"+"00"+"96"+"32"+"0000"+"0352")
	r, _ := Parse('5', nil, mfr)
	if r.CO2 != 850 || r.Battery != -1 {
		t.Errorf("unexpected: %+v", r)
	}
	// Pro CO2 以外では CO2 を読まない
	r, _ = Parse('4', nil, mfr)
	if r.CO2 != 0 {
		t.Errorf("unexpected CO2 for Meter Pro: %+v", r)
	}
}

func TestParseTooShort(t *testing.T) {
	if _, ok := Parse('T', mustHex(t, "540064"), nil); ok {
		t.Error("expected failure")
	}
}
