// Package bulb は SwitchBot スマート電球 (Color Bulb) の BLE プロトコルを扱う。
//
// 仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/colorbulb.md
package bulb

import (
	"encoding/binary"
	"fmt"
)

// DeviceTypes は Service Data 上の Color Bulb のデバイス種別 (u: 通常, U: ペアリングモード)。
const DeviceTypes = "uU"

// 色温度 (K) の範囲。
const (
	MinColorTemp = 2700
	MaxColorTemp = 6500
)

// コマンドは 0x57 (magic) 0x0F (expansion command) から始まる。
var (
	cmdPrefix = []byte{0x57, 0x0F, 0x47, 0x01}

	CmdQuery  = []byte{0x57, 0x0F, 0x48, 0x01}
	CmdOn     = withPrefix(0x01)
	CmdOff    = withPrefix(0x02)
	CmdToggle = withPrefix(0x03)
)

func withPrefix(b ...byte) []byte {
	return append(append([]byte{}, cmdPrefix...), b...)
}

// levelByte は明るさを 0〜100 に収めて 1 バイトにする。
func levelByte(level int) byte {
	if level <= 0 {
		return 0
	}
	if level >= 100 {
		return 100
	}
	return byte(level)
}

// kelvinBytes は色温度を範囲内に収めて 2 バイト (big endian) にする。
func kelvinBytes(kelvin int) (hi, lo byte) {
	k := uint16(MinColorTemp)
	switch {
	case kelvin >= MaxColorTemp:
		k = MaxColorTemp
	case kelvin > MinColorTemp:
		k = uint16(kelvin)
	}
	return byte(k >> 8), byte(k & 0xFF)
}

// CmdBrightness は明るさ (0〜100) を変えるコマンド: 57 0F 47 01 14 <level>
func CmdBrightness(level int) []byte {
	return withPrefix(0x14, levelByte(level))
}

// CmdColor は明るさと RGB を変えるコマンド: 57 0F 47 01 12 <level> <R> <G> <B>
func CmdColor(level int, r, g, b uint8) []byte {
	return withPrefix(0x12, levelByte(level), r, g, b)
}

// CmdColorTemp は明るさと色温度を変えるコマンド: 57 0F 47 01 13 <level> <kelvin 2byte big endian>
//
// 公式ドキュメントには kelvin のエンコードが明記されていないため、
// pySwitchbot (Home Assistant) の実装に合わせて 2 バイト big endian としている。
func CmdColorTemp(level, kelvin int) []byte {
	hi, lo := kelvinBytes(kelvin)
	return withPrefix(0x13, levelByte(level), hi, lo)
}

// Adv はアドバタイズ (Manufacturer Data) から読み取れる状態。
type Adv struct {
	Seq        uint8
	On         bool
	Brightness int
	Mode       string
}

// ParseAdv は company ID を除いた Manufacturer Data を解析する。
//
//	[0:6] MAC, [6] seq, [7] bit7=power bit6-0=brightness,
//	[8] bit2-0=light state (1 white, 2 color, 3 dynamic)
func ParseAdv(d []byte) (Adv, bool) {
	if len(d) < 9 {
		return Adv{}, false
	}
	return Adv{
		Seq:        d[6],
		On:         d[7]&0x80 != 0,
		Brightness: int(d[7] & 0x7F),
		Mode:       modeName(d[8] & 0x07),
	}, true
}

func modeName(m byte) string {
	switch m {
	case 1:
		return "white"
	case 2:
		return "color"
	case 3:
		return "dynamic"
	default:
		return fmt.Sprintf("unknown(%d)", m)
	}
}

// State はコマンド応答から読み取った状態。
type State struct {
	On         bool
	Brightness int
	R, G, B    uint8
	ColorTemp  int
	Mode       string
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (s State) String() string {
	return fmt.Sprintf("power=%s brightness=%d%% rgb=#%02x%02x%02x temp=%dK mode=%s",
		onOff(s.On), s.Brightness, s.R, s.G, s.B, s.ColorTemp, s.Mode)
}

func (a Adv) String() string {
	return fmt.Sprintf("power=%s brightness=%d%% mode=%s", onOff(a.On), a.Brightness, a.Mode)
}

// ParseResponse は電球からの通知 (応答) を解析する。
//
//	[0] 0x01=OK, [1] bit7=power, [2] brightness, [3..5] RGB,
//	[6..7] color temp, [10] current mode
func ParseResponse(b []byte) (State, error) {
	if len(b) == 0 {
		return State{}, fmt.Errorf("空の応答")
	}
	if b[0] != 0x01 {
		return State{}, fmt.Errorf("デバイスがエラーを返しました: status=0x%02x raw=%x", b[0], b)
	}
	if len(b) < 11 {
		return State{}, fmt.Errorf("応答が短すぎます: raw=%x", b)
	}
	return State{
		On:         b[1]&0x80 != 0,
		Brightness: int(b[2]),
		R:          b[3],
		G:          b[4],
		B:          b[5],
		ColorTemp:  int(binary.BigEndian.Uint16(b[6:8])),
		Mode:       modeName(b[10]),
	}, nil
}
