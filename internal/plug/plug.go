// Package plug は SwitchBot プラグミニ (Plug Mini) の BLE プロトコルを扱う。
//
// 仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/plugmini.md
package plug

import (
	"fmt"
	"strings"
)

// DeviceTypes は Service Data 上のプラグミニのデバイス種別 (US: g/G, JP: j/J)。
const DeviceTypes = "gGjJ"

// コマンド。0x57 (magic) 0x0F (expansion command) から始まる。
var (
	CmdOn     = []byte{0x57, 0x0F, 0x50, 0x01, 0x01, 0x80}
	CmdOff    = []byte{0x57, 0x0F, 0x50, 0x01, 0x01, 0x00}
	CmdStatus = []byte{0x57, 0x0F, 0x51, 0x01}

	// CmdToggle は ON/OFF を切り替えるコマンド。
	// 公式ドキュメントの表が崩れていて例もないため、表から読み取った値 (pySwitchbot と同じ) にしている。
	CmdToggle = []byte{0x57, 0x0F, 0x50, 0x01, 0x02, 0x80}
)

// Adv はアドバタイズ (Manufacturer Data) から読み取れる状態。
type Adv struct {
	On       bool    `json:"on"`
	Delay    bool    `json:"delay"`
	Timer    bool    `json:"timer"`
	Overload bool    `json:"overload"`
	PowerW   float64 `json:"power_w"`
	WiFiRSSI int     `json:"wifi_rssi"`
}

// ParseAdv は company ID を除いた Manufacturer Data を解析する。
// (公式ドキュメントの表は company ID を Byte 0-1 として数えているので、ここでは 2 を引いた位置になる)
//
//	[0:6] MAC, [6] seq, [7] 0x80=ON 0x00=OFF,
//	[8] bit0=delay bit1=timer bit2=UTC 同期済み, [9] Wi-Fi RSSI,
//	[10] bit7=過負荷 (15A 超) bit6-0=電力の上位, [11] 電力の下位
//
// 電力の単位と RSSI の符号は公式ドキュメントに記載がないため、
// pySwitchbot と同じく電力は 0.1W 単位、RSSI は負の dBm として扱う。
func ParseAdv(d []byte) (Adv, bool) {
	if len(d) < 12 {
		return Adv{}, false
	}
	raw := int(d[10]&0x7F)<<8 | int(d[11])
	return Adv{
		On:       d[7]&0x80 != 0,
		Delay:    d[8]&0x01 != 0,
		Timer:    d[8]&0x02 != 0,
		Overload: d[10]&0x80 != 0,
		PowerW:   float64(raw) / 10,
		WiFiRSSI: -int(d[9]),
	}, true
}

func (a Adv) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "power=%s load=%.1fW wifi_rssi=%d", onOff(a.On), a.PowerW, a.WiFiRSSI)
	if a.Overload {
		b.WriteString(" OVERLOAD")
	}
	if a.Timer {
		b.WriteString(" timer=yes")
	}
	if a.Delay {
		b.WriteString(" delay=yes")
	}
	return b.String()
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// ParseResponse はコマンド応答から ON/OFF を返す。
//
//	[0] 0x01=OK, [1] 0x80=ON 0x00=OFF
func ParseResponse(b []byte) (on bool, err error) {
	if len(b) == 0 {
		return false, fmt.Errorf("空の応答")
	}
	if b[0] != 0x01 {
		return false, fmt.Errorf("デバイスがエラーを返しました: status=0x%02x raw=%x", b[0], b)
	}
	if len(b) < 2 {
		return false, fmt.Errorf("応答が短すぎます: raw=%x", b)
	}
	return b[1]&0x80 != 0, nil
}
