package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/yteraoka/sbot-ble/internal/bulb"
	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

const bulbUsage = `Usage: sbot-ble bulb [flags] <command> [args]

Commands:
  scan                                    近くの電球を探して一覧表示
  status     <MAC|all>                    状態を取得
  on         <MAC|all>                    点灯
  off        <MAC|all>                    消灯
  toggle     <MAC|all>                    点灯/消灯を切り替え
  brightness <MAC|all> <0-100>            明るさ (%)
  color      <MAC|all> <R> <G> <B> [明るさ]  RGB (各 0-255)
  temp       <MAC|all> <2700-6500> [明るさ]  色温度 (K)

明るさを省略すると、アドバタイズから読んだ現在の明るさを使います。

Flags:
`

func runBulb(opts *options, args []string) error {
	fs := flag.NewFlagSet("sbot-ble bulb", flag.ContinueOnError)
	opts.register(fs)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), bulbUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}

	args = fs.Args()
	if len(args) == 0 {
		fs.Usage()
		return errUsage
	}
	usageErr := func() error { fs.Usage(); return errUsage }

	if args[0] == "scan" {
		return bulbScan(opts)
	}
	if len(args) < 2 {
		return usageErr()
	}
	cmdName, target, rest := args[0], args[1], args[2:]

	// 明るさ省略時は電球ごとの現在値を使うため、コマンドは電球ごとに組み立てる。
	var build func(d *switchbot.Device) []byte
	brightnessOr := func(d *switchbot.Device, idx int) int {
		if len(rest) > idx {
			return mustInt(rest[idx], 0, 100)
		}
		if adv, ok := bulb.ParseAdv(d.ManufacturerData); ok && adv.Brightness > 0 {
			return adv.Brightness
		}
		return 100
	}

	switch cmdName {
	case "status":
		build = func(*switchbot.Device) []byte { return bulb.CmdQuery }
	case "on":
		build = func(*switchbot.Device) []byte { return bulb.CmdOn }
	case "off":
		build = func(*switchbot.Device) []byte { return bulb.CmdOff }
	case "toggle":
		build = func(*switchbot.Device) []byte { return bulb.CmdToggle }
	case "brightness":
		if len(rest) < 1 {
			return usageErr()
		}
		lvl := mustInt(rest[0], 0, 100)
		build = func(*switchbot.Device) []byte { return bulb.CmdBrightness(lvl) }
	case "color":
		if len(rest) < 3 {
			return usageErr()
		}
		r, g, b := mustUint8(rest[0]), mustUint8(rest[1]), mustUint8(rest[2])
		if len(rest) > 3 {
			mustInt(rest[3], 0, 100)
		}
		build = func(d *switchbot.Device) []byte {
			return bulb.CmdColor(brightnessOr(d, 3), r, g, b)
		}
	case "temp":
		if len(rest) < 1 {
			return usageErr()
		}
		k := mustInt(rest[0], bulb.MinColorTemp, bulb.MaxColorTemp)
		if len(rest) > 1 {
			mustInt(rest[1], 0, 100)
		}
		build = func(d *switchbot.Device) []byte { return bulb.CmdColorTemp(brightnessOr(d, 1), k) }
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmdName)
		return usageErr()
	}

	targets, err := findBulbs(opts, target)
	if err != nil {
		return err
	}

	failed := 0
	for _, d := range targets {
		raw, err := switchbot.Request(d, build(d), opts.timeout)
		if err == nil {
			var st bulb.State
			if st, err = bulb.ParseResponse(raw); err == nil {
				fmt.Printf("%s: %s\n", d.MAC(), st)
				continue
			}
		}
		fmt.Fprintf(os.Stderr, "%s: error: %v\n", d.MAC(), err)
		failed++
	}
	if failed > 0 {
		return fmt.Errorf("%d 台の電球で失敗しました", failed)
	}
	return nil
}

func isBulb(d *switchbot.Device) bool { return d.Type == bulb.DeviceType }

func bulbScan(opts *options) error {
	if err := switchbot.Enable(); err != nil {
		return err
	}
	devs, err := switchbot.Scan(switchbot.ScanOptions{
		Timeout: opts.scan,
		Filter:  isBulb,
		Debug:   opts.debugWriter(),
	})
	if err != nil {
		return err
	}
	if len(devs) == 0 {
		return errors.New("電球が見つかりませんでした (-debug で受信内容を確認できます)")
	}
	for _, d := range devs {
		line := fmt.Sprintf("%s  rssi=%d", d.MAC(), d.RSSI)
		if adv, ok := bulb.ParseAdv(d.ManufacturerData); ok {
			line += "  " + adv.String()
		}
		if d.Name != "" {
			line += "  name=" + d.Name
		}
		fmt.Println(line)
	}
	return nil
}

// findBulbs は target (MAC または "all") に該当する電球を探す。
func findBulbs(opts *options, target string) ([]*switchbot.Device, error) {
	if err := switchbot.Enable(); err != nil {
		return nil, err
	}
	match := func(d *switchbot.Device) bool {
		return isBulb(d) && (target == "all" || d.Matches(target))
	}
	so := switchbot.ScanOptions{
		Timeout: opts.scan,
		Filter:  match,
		Debug:   opts.debugWriter(),
	}
	if target != "all" {
		so.Done = match // 目的の電球が見つかったらすぐ打ち切る
	}
	devs, err := switchbot.Scan(so)
	if err != nil {
		return nil, err
	}
	if len(devs) == 0 {
		return nil, fmt.Errorf("対象の電球が見つかりません: %s (先に \"sbot-ble bulb scan\" で確認してください)", target)
	}
	return devs, nil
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
