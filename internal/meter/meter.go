// Package meter は SwitchBot 温湿度計 (Meter / Meter Plus / Meter Pro / Meter Pro CO2 /
// 防水温湿度計) のアドバタイズを解析する。
//
// 仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/meter.md
package meter

import (
	"fmt"
	"strings"
)

// DeviceTypes は Service Data 上の温湿度計のデバイス種別。
// T/t: Meter, i/I: Meter Plus, w/W: 防水温湿度計, 4: Meter Pro, 5: Meter Pro CO2
const DeviceTypes = "TtiIwW45"

const typeProCO2 = '5'

// Reading は温湿度計の測定値。
type Reading struct {
	TemperatureC float64 `json:"temperature_c"`
	Humidity     int     `json:"humidity"`
	// Fahrenheit は本体の表示単位が °F に設定されているか。値は常に °C で返す。
	Fahrenheit bool `json:"fahrenheit_display"`
	// Battery は電池残量 (%)。Service Data がまだ届いていなければ -1。
	Battery int `json:"battery"`
	// CO2 は CO2 濃度 (ppm)。Meter Pro CO2 以外は 0。
	CO2 int `json:"co2_ppm,omitempty"`
}

// Parse は Service Data (UUID を除く) と Manufacturer Data (company ID を除く) から測定値を読む。
//
// 温湿度は Manufacturer Data の [8:11] を優先し、なければ Service Data の [3:6] を使う
// (公式ドキュメントにある pySwitchbot の動作と同じ)。どちらも次の 3 バイト:
//
//	[0] bit3-0=温度の小数 (0.1℃), [1] bit7=符号 (1 で正) bit6-0=温度の整数,
//	[2] bit7=表示単位 (1 で ℉) bit6-0=湿度 (%)
//
// 電池残量は Service Data の [2] bit6-0、CO2 は Manufacturer Data の [13:15] (big endian)。
func Parse(typ byte, svc, mfr []byte) (Reading, bool) {
	var th []byte
	switch {
	case len(mfr) >= 11:
		th = mfr[8:11]
	case len(svc) >= 6:
		th = svc[3:6]
	default:
		return Reading{}, false
	}

	// 負の温度は「整数 + 小数」に符号を付ける (pySwitchbot と同じ。公式ドキュメントには記載がない)。
	t := float64(th[1]&0x7F) + float64(th[0]&0x0F)/10
	if th[1]&0x80 == 0 {
		t = -t
	}
	r := Reading{
		TemperatureC: t,
		Humidity:     int(th[2] & 0x7F),
		Fahrenheit:   th[2]&0x80 != 0,
		Battery:      -1,
	}
	if len(svc) >= 3 {
		r.Battery = int(svc[2] & 0x7F)
	}
	if typ == typeProCO2 && len(mfr) >= 15 {
		r.CO2 = int(mfr[13])<<8 | int(mfr[14])
	}
	return r, true
}

// TemperatureF は温度を ℉ で返す。
func (r Reading) TemperatureF() float64 { return r.TemperatureC*9/5 + 32 }

func (r Reading) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "temp=%.1f°C humidity=%d%%", r.TemperatureC, r.Humidity)
	if r.CO2 > 0 {
		fmt.Fprintf(&b, " co2=%dppm", r.CO2)
	}
	if r.Battery >= 0 {
		fmt.Fprintf(&b, " battery=%d%%", r.Battery)
	}
	return b.String()
}

// Key は watch で「値が変わったか」を判定するための文字列。
func (r Reading) Key() string { return r.String() }

// Model はデバイス種別から機種名を返す。
func Model(typ byte) string {
	switch typ {
	case 'T', 't':
		return "Meter"
	case 'i', 'I':
		return "Meter Plus"
	case 'w', 'W':
		return "Outdoor Meter"
	case '4':
		return "Meter Pro"
	case typeProCO2:
		return "Meter Pro CO2"
	default:
		return fmt.Sprintf("unknown(%q)", typ)
	}
}
