// Package bot は SwitchBot Bot (ボタンを押すデバイス) の BLE プロトコルを扱う。
//
// 仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/bot.md
package bot

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

// DeviceType は Service Data 上の Bot のデバイス種別。
const DeviceType = 'H'

// コマンド番号 (REQ byte 1 の bit3-0)。
const (
	cmdAction  = 0x01 // 動作の実行
	cmdGetInfo = 0x02 // 基本情報の取得
)

// 動作 (cmdAction のペイロード)。
const (
	actionPress = 0x00 // 押して戻る
	actionOn    = 0x01 // スイッチモードで ON
	actionOff   = 0x02 // スイッチモードで OFF
)

// build はコマンドを組み立てる。
//
// パスワード未設定: 57 <cmd> <payload...>
// パスワード設定時: 57 <0x10|cmd> <CRC32(password) 4byte big endian> <payload...>
//
// ヘッダ byte 1 の bit5-4 が暗号化モード。パスワード付き (モード 1) の形式は
// 公式ドキュメントに記載がないため、pySwitchbot (Home Assistant) の実装に合わせている。
func build(password string, cmd byte, payload ...byte) []byte {
	if password == "" {
		return append([]byte{0x57, cmd}, payload...)
	}
	b := []byte{0x57, 0x10 | cmd}
	b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(password)))
	return append(b, payload...)
}

// CmdPress は「押して戻る」コマンド。
func CmdPress(password string) []byte { return build(password, cmdAction, actionPress) }

// CmdOn はスイッチモードで ON にするコマンド。
func CmdOn(password string) []byte { return build(password, cmdAction, actionOn) }

// CmdOff はスイッチモードで OFF にするコマンド。
func CmdOff(password string) []byte { return build(password, cmdAction, actionOff) }

// CmdInfo は基本情報 (バッテリー・ファームウェアなど) を取得するコマンド。
func CmdInfo(password string) []byte { return build(password, cmdGetInfo) }

// Adv はアドバタイズ (Service Data) から読み取れる状態。
type Adv struct {
	Encrypted  bool // パスワード設定あり
	SwitchMode bool // true: スイッチ (ON/OFF) モード, false: 押すモード
	On         bool // スイッチモードでの状態
	Battery    int
}

// ParseAdv は Service Data (UUID を除く) を解析する。
//
//	[0] bit7=暗号化, bit6-0=種別 'H'
//	[1] bit7=スイッチモード, bit6=状態 (0 ON, 1 OFF)
//	[2] bit6-0=バッテリー (%)
func ParseAdv(svc []byte) (Adv, bool) {
	if len(svc) < 3 || svc[0]&0x7F != DeviceType {
		return Adv{}, false
	}
	return Adv{
		Encrypted:  svc[0]&0x80 != 0,
		SwitchMode: svc[1]&0x80 != 0,
		On:         svc[1]&0x40 == 0,
		Battery:    int(svc[2] & 0x7F),
	}, true
}

func (a Adv) String() string {
	s := "mode=press"
	if a.SwitchMode {
		s = "mode=switch state=" + onOff(a.On)
	}
	s += fmt.Sprintf(" battery=%d%%", a.Battery)
	if a.Encrypted {
		s += " password=yes"
	}
	return s
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// statusError は応答 byte 0 のステータスを error にする。0x01 (OK) なら nil。
func statusError(b []byte) error {
	if len(b) == 0 {
		return fmt.Errorf("空の応答")
	}
	switch b[0] {
	case 0x01:
		return nil
	case 0x02:
		return fmt.Errorf("デバイスがエラーを返しました")
	case 0x03:
		return fmt.Errorf("デバイスが処理中です (busy)")
	case 0x04:
		return fmt.Errorf("プロトコルのバージョンが合いません")
	case 0x05:
		return fmt.Errorf("このモードでは実行できないコマンドです (押すモードとスイッチモードを確認してください)")
	case 0x06:
		return fmt.Errorf("バッテリー残量が少なすぎます")
	case 0x07:
		return fmt.Errorf("パスワードが設定されています (-password を指定してください)")
	case 0x08:
		return fmt.Errorf("パスワードは設定されていません (-password を外してください)")
	case 0x09:
		return fmt.Errorf("パスワードが違います")
	case 0x0A:
		return fmt.Errorf("この暗号化方式には対応していません")
	default:
		return fmt.Errorf("不明なステータス 0x%02x (raw=%x)", b[0], b)
	}
}

// ParseActionResponse は動作コマンドの応答を確認する。
func ParseActionResponse(b []byte) error { return statusError(b) }

// Info は基本情報。
type Info struct {
	Battery    int
	Firmware   string
	Strength   int  // 押す強さ
	SwitchMode bool // true: スイッチ (ON/OFF) モード
	Inverse    bool // 動作の向きを反転
	HoldSecs   int  // 長押し時間 (秒)
}

func (i Info) String() string {
	mode := "press"
	if i.SwitchMode {
		mode = "switch"
	}
	return fmt.Sprintf("battery=%d%% firmware=%s mode=%s inverse=%t hold=%ds",
		i.Battery, i.Firmware, mode, i.Inverse, i.HoldSecs)
}

// ParseInfoResponse は基本情報取得の応答を解析する。
//
//	[0] status, [1] battery, [2] firmware (×10), [3] strength,
//	[4:6] ADC, [6:8] motor calibration, [8] timer num,
//	[9] act mode (bit7-4: 0 押す/1 スイッチ, bit3-0: 反転), [10] hold time
func ParseInfoResponse(b []byte) (Info, error) {
	if err := statusError(b); err != nil {
		return Info{}, err
	}
	if len(b) < 11 {
		return Info{}, fmt.Errorf("応答が短すぎます: raw=%x", b)
	}
	return Info{
		Battery:    int(b[1]),
		Firmware:   fmt.Sprintf("%d.%d", b[2]/10, b[2]%10),
		Strength:   int(b[3]),
		SwitchMode: b[9]>>4 == 1,
		Inverse:    b[9]&0x0F != 0,
		HoldSecs:   int(b[10]),
	}, nil
}
