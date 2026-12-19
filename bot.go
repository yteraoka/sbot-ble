package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/yteraoka/sbot-ble/internal/bot"
	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

const botUsage = `Usage: sbot-ble bot [flags] <command> [args]

Commands:
  scan                 近くの Bot を探して一覧表示
  status <MAC|all>     バッテリー・ファームウェア・モードなどを取得
  press  <MAC|all>     押す (押すモード)
  on     <MAC|all>     ON にする (スイッチモード)
  off    <MAC|all>     OFF にする (スイッチモード)

アプリで Bot にパスワードを設定している場合は -password か
環境変数 SBOT_BLE_BOT_PASSWORD で指定してください。

Flags:
`

var botKind = deviceKind{types: string(rune(bot.DeviceType)), cmd: "bot", label: "Bot"}

func runBot(opts *options, args []string) error {
	fs := flag.NewFlagSet("sbot-ble bot", flag.ContinueOnError)
	opts.register(fs)
	// 既定値に環境変数の値を入れるとヘルプに表示されてしまうので、解析後に補う。
	password := fs.String("password", "", "Bot のパスワード (省略時は環境変数 SBOT_BLE_BOT_PASSWORD)")
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), botUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *password == "" {
		*password = os.Getenv("SBOT_BLE_BOT_PASSWORD")
	}
	args = fs.Args()
	if len(args) == 0 {
		fs.Usage()
		return errUsage
	}
	usageErr := func() error { fs.Usage(); return errUsage }

	if args[0] == "scan" {
		return botScan(opts)
	}
	if len(args) != 2 {
		return usageErr()
	}
	cmdName, target := args[0], args[1]

	var run func(d *switchbot.Device) (string, error)
	action := func(cmd []byte, done string) func(*switchbot.Device) (string, error) {
		return func(d *switchbot.Device) (string, error) {
			raw, err := switchbot.Request(d, cmd, opts.timeout)
			if err != nil {
				return "", err
			}
			if err := bot.ParseActionResponse(raw); err != nil {
				return "", err
			}
			return done, nil
		}
	}

	switch cmdName {
	case "press":
		run = action(bot.CmdPress(*password), "pressed")
	case "on":
		run = action(bot.CmdOn(*password), "on")
	case "off":
		run = action(bot.CmdOff(*password), "off")
	case "status":
		run = func(d *switchbot.Device) (string, error) {
			raw, err := switchbot.Request(d, bot.CmdInfo(*password), opts.timeout)
			if err != nil {
				return "", err
			}
			info, err := bot.ParseInfoResponse(raw)
			if err != nil {
				return "", err
			}
			out := info.String()
			// ON/OFF の状態は基本情報に含まれないのでアドバタイズから補う。
			if adv, ok := bot.ParseAdv(d.ServiceData); ok && info.SwitchMode {
				out += " state=" + onOff(adv.On)
			}
			return out, nil
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmdName)
		return usageErr()
	}

	targets, err := findDevices(opts, botKind, target)
	if err != nil {
		return err
	}
	if *password == "" {
		for _, d := range targets {
			if adv, ok := bot.ParseAdv(d.ServiceData); ok && adv.Encrypted {
				fmt.Fprintf(os.Stderr, "%s: warning: パスワードが設定されているようです (-password を指定してください)\n", d.MAC())
			}
		}
	}
	return forEach(targets, botKind, run)
}

func botScan(opts *options) error {
	devs, err := scanDevices(opts, botKind)
	if err != nil {
		return err
	}
	for _, d := range devs {
		state := ""
		if adv, ok := bot.ParseAdv(d.ServiceData); ok {
			state = adv.String()
		}
		fmt.Println(scanLine(d, state))
	}
	return nil
}
