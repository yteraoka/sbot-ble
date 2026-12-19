package main

import (
	"flag"
	"fmt"
	"os"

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

	targets, err := findDevices(opts, bulbKind, target)
	if err != nil {
		return err
	}
	return forEach(targets, bulbKind, func(d *switchbot.Device) (string, error) {
		raw, err := switchbot.Request(d, build(d), opts.timeout)
		if err != nil {
			return "", err
		}
		st, err := bulb.ParseResponse(raw)
		if err != nil {
			return "", err
		}
		return st.String(), nil
	})
}

var bulbKind = deviceKind{types: bulb.DeviceTypes, cmd: "bulb", label: "電球"}

func bulbScan(opts *options) error {
	devs, err := scanDevices(opts, bulbKind)
	if err != nil {
		return err
	}
	for _, d := range devs {
		state := ""
		if adv, ok := bulb.ParseAdv(d.ManufacturerData); ok {
			state = adv.String()
		}
		fmt.Println(scanLine(d, state))
	}
	return nil
}
