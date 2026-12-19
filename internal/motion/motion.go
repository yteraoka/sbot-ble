// Package motion は SwitchBot 人感センサー (Motion Sensor) のアドバタイズを解析する。
//
// 仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/motionsensor.md
package motion

import (
	"fmt"
	"strings"
)

// DeviceTypes は Service Data 上の人感センサーのデバイス種別 (S: ペアリングモード, s: 通常)。
const DeviceTypes = "Ss"

// State は人感センサーの状態。
type State struct {
	Motion bool `json:"motion"`
	// SinceLastMotionSec は最後に動きを検知してからの秒数。
	SinceLastMotionSec int    `json:"since_last_motion_sec"`
	Light              string `json:"light"`    // dark / bright
	Distance           string `json:"distance"` // long / middle / short (検知距離の設定)
	Battery            int    `json:"battery"`
	LED                bool   `json:"led"`
}

// Parse は Service Data (UUID を除く) を解析する。
//
//	[1] bit7=テスト済み bit6=動きあり, [2] bit6-0=電池 (%),
//	[3:5] 最後の検知からの秒数の下位 16 bit (big endian),
//	[5] bit7=秒数の bit16, bit5=LED, bit4=IoT, bit3-2=検知距離 (0 長, 1 中, 2 短),
//	    bit1-0=明るさ (1 暗い, 2 明るい)
func Parse(svc []byte) (State, bool) {
	if len(svc) < 6 {
		return State{}, false
	}
	since := int(svc[5]>>7)<<16 | int(svc[3])<<8 | int(svc[4])
	return State{
		Motion:             svc[1]&0x40 != 0,
		SinceLastMotionSec: since,
		Light:              lightName(svc[5] & 0x03),
		Distance:           distanceName((svc[5] >> 2) & 0x03),
		Battery:            int(svc[2] & 0x7F),
		LED:                svc[5]&0x20 != 0,
	}, true
}

func lightName(v byte) string {
	switch v {
	case 1:
		return "dark"
	case 2:
		return "bright"
	default:
		return "unknown"
	}
}

func distanceName(v byte) string {
	switch v {
	case 0:
		return "long"
	case 1:
		return "middle"
	case 2:
		return "short"
	default:
		return "unknown"
	}
}

func (s State) String() string {
	var b strings.Builder
	if s.Motion {
		b.WriteString("motion=yes")
	} else {
		b.WriteString("motion=no")
	}
	fmt.Fprintf(&b, " last_motion=%s ago light=%s battery=%d%%",
		formatDuration(s.SinceLastMotionSec), s.Light, s.Battery)
	return b.String()
}

// Key は watch で「状態が変わったか」を判定するための文字列。
// 最後の検知からの秒数は常に増えるので含めない。
func (s State) Key() string {
	return fmt.Sprintf("%t/%s/%d", s.Motion, s.Light, s.Battery)
}

func formatDuration(sec int) string {
	switch {
	case sec < 60:
		return fmt.Sprintf("%ds", sec)
	case sec < 3600:
		return fmt.Sprintf("%dm%02ds", sec/60, sec%60)
	default:
		return fmt.Sprintf("%dh%02dm", sec/3600, sec%3600/60)
	}
}
