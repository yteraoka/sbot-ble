package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/yteraoka/sbot-ble/internal/plug"
	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

const plugUsage = `Usage: sbot-ble plug [flags] <command> [args]

Commands:
  scan                 近くのプラグミニを探して一覧表示 (ON/OFF・消費電力)
  status <MAC|all>     ON/OFF と消費電力を取得
  on     <MAC|all>     ON にする
  off    <MAC|all>     OFF にする
  toggle <MAC|all>     ON/OFF を切り替える

Flags:
`

var plugKind = deviceKind{types: plug.DeviceTypes, cmd: "plug", label: "プラグミニ"}

func runPlug(opts *options, args []string) error {
	fs := flag.NewFlagSet("sbot-ble plug", flag.ContinueOnError)
	opts.register(fs)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), plugUsage)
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
		return plugScan(opts)
	}
	if len(args) != 2 {
		return usageErr()
	}
	cmdName, target := args[0], args[1]

	var cmd []byte
	switch cmdName {
	case "status":
		cmd = plug.CmdStatus
	case "on":
		cmd = plug.CmdOn
	case "off":
		cmd = plug.CmdOff
	case "toggle":
		cmd = plug.CmdToggle
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmdName)
		return usageErr()
	}

	targets, err := findDevices(opts, plugKind, target)
	if err != nil {
		return err
	}
	return forEach(targets, plugKind, func(d *switchbot.Device) (string, error) {
		raw, err := switchbot.Request(d, cmd, opts.timeout)
		if err != nil {
			return "", err
		}
		on, err := plug.ParseResponse(raw)
		if err != nil {
			return "", err
		}
		out := "power=" + onOff(on)
		// 消費電力は応答に含まれないので、スキャン時のアドバタイズから補う。
		if cmdName == "status" {
			if adv, ok := plug.ParseAdv(d.ManufacturerData); ok {
				out += fmt.Sprintf(" load=%.1fW", adv.PowerW)
				if adv.Overload {
					out += " OVERLOAD"
				}
			}
		}
		return out, nil
	})
}

func plugScan(opts *options) error {
	devs, err := scanDevices(opts, plugKind)
	if err != nil {
		return err
	}
	for _, d := range devs {
		state := ""
		if adv, ok := plug.ParseAdv(d.ManufacturerData); ok {
			state = adv.String()
		}
		fmt.Println(scanLine(d, state))
	}
	return nil
}
