package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

// deviceKind はサブコマンドで扱うデバイスの種類。
type deviceKind struct {
	types string // Service Data のデバイス種別 (1 文字ずつ)
	cmd   string // サブコマンド名 (bulb, bot など)
	label string // 表示名
}

func (k deviceKind) is(d *switchbot.Device) bool {
	return d.Type != 0 && strings.IndexByte(k.types, d.Type) >= 0
}

// scanDevices は k の種類のデバイスをすべて探す。1 台もなければエラー。
func scanDevices(opts *options, k deviceKind) ([]*switchbot.Device, error) {
	if err := switchbot.Enable(); err != nil {
		return nil, err
	}
	devs, err := switchbot.Scan(switchbot.ScanOptions{
		Timeout:  opts.scan,
		Filter:   k.is,
		Debug:    opts.debugWriter(),
		DebugAll: opts.debugAll,
	})
	if err != nil {
		return nil, err
	}
	if len(devs) == 0 {
		return nil, fmt.Errorf("%sが見つかりませんでした (-debug で受信内容を確認できます)", k.label)
	}
	return devs, nil
}

// findDevices は target (MAC または "all") に該当する k の種類のデバイスを探す。
func findDevices(opts *options, k deviceKind, target string) ([]*switchbot.Device, error) {
	if err := switchbot.Enable(); err != nil {
		return nil, err
	}
	match := func(d *switchbot.Device) bool {
		return k.is(d) && (target == "all" || d.Matches(target))
	}
	so := switchbot.ScanOptions{
		Timeout:  opts.scan,
		Filter:   match,
		Debug:    opts.debugWriter(),
		DebugAll: opts.debugAll,
	}
	if target != "all" {
		so.Done = match // 目的のデバイスが見つかったらすぐ打ち切る
	}
	devs, err := switchbot.Scan(so)
	if err != nil {
		return nil, err
	}
	if len(devs) == 0 {
		return nil, fmt.Errorf("対象の%sが見つかりません: %s (先に \"sbot-ble %s scan\" で確認してください)",
			k.label, target, k.cmd)
	}
	return devs, nil
}

// scanLine は scan の 1 行分 (MAC・RSSI・状態・名前) を作る。
func scanLine(d *switchbot.Device, state string) string {
	line := fmt.Sprintf("%s  rssi=%d", d.MAC(), d.RSSI)
	if state != "" {
		line += "  " + state
	}
	if d.Name != "" {
		line += "  name=" + d.Name
	}
	return line
}

// forEach はデバイスごとに fn を実行し、結果か失敗を表示する。
func forEach(devs []*switchbot.Device, k deviceKind, fn func(*switchbot.Device) (string, error)) error {
	failed := 0
	for _, d := range devs {
		out, err := fn(d)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: error: %v\n", d.MAC(), err)
			failed++
			continue
		}
		fmt.Printf("%s: %s\n", d.MAC(), out)
	}
	if failed > 0 {
		return fmt.Errorf("%d 台の%sで失敗しました", failed, k.label)
	}
	return nil
}

// mustUint8 は 0〜255 の整数を読む。範囲外なら使い方の誤りとして終了する。
func mustUint8(s string) uint8 {
	v := mustInt(s, 0, 255)
	if v < 0 || v > 255 {
		return 0 // mustInt で終了しているので到達しない
	}
	return uint8(v)
}

func mustInt(s string, lo, hi int) int {
	v, err := strconv.Atoi(s)
	if err != nil || v < lo || v > hi {
		fmt.Fprintf(os.Stderr, "error: 値 %q は %d〜%d の整数で指定してください\n", s, lo, hi)
		os.Exit(2)
	}
	return v
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
