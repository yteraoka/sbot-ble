// sbot-ble は Bluetooth (BLE) で SwitchBot デバイスを直接操作するコマンド。
// クラウド API やトークンは使わない。
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"
)

// version はリリース時に -ldflags "-X main.version=..." で上書きする。
var version = ""

// errUsage は使い方の誤り (終了コード 2)。
var errUsage = errors.New("usage error")

// options は全サブコマンド共通のフラグ。
type options struct {
	scan    time.Duration
	timeout time.Duration
	debug   bool
	// debugAll は SwitchBot 以外のアドバタイズも表示する。
	debugAll bool
	// scanSet はデバイス名より前で -scan が指定されたか。
	scanSet bool
}

func defaultOptions() options {
	return options{scan: 5 * time.Second, timeout: 10 * time.Second}
}

// register はフラグを fs に登録する。既定値は o の現在値なので、
// "sbot-ble -scan 10s bulb ..." と "sbot-ble bulb -scan 10s ..." のどちらでも指定できる。
func (o *options) register(fs *flag.FlagSet) {
	fs.DurationVar(&o.scan, "scan", o.scan, "スキャン時間")
	fs.DurationVar(&o.timeout, "timeout", o.timeout, "接続・応答待ちのタイムアウト")
	fs.BoolVar(&o.debug, "debug", o.debug, "受信した SwitchBot のアドバタイズを stderr に表示")
	fs.BoolVar(&o.debugAll, "debug-all", o.debugAll, "SwitchBot 以外も含め、受信したすべてのアドバタイズを stderr に表示")
}

func (o *options) debugWriter() io.Writer {
	if o.debug || o.debugAll {
		return os.Stderr
	}
	return nil
}

const usage = `Usage: sbot-ble [flags] <device> <command> [args]

Devices:
  bulb      スマート電球 (Color Bulb)
  bot       ボタンを押す Bot
  plug      プラグミニ
  meter     温湿度計 (Meter / Plus / Pro / Pro CO2 / 防水)
  motion    人感センサー
  version   バージョンを表示

"sbot-ble <device> -h" で各デバイスのコマンドを表示します。

Flags:
`

func main() {
	err := run(os.Args[1:])
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errUsage):
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	opts := defaultOptions()
	fs := flag.NewFlagSet("sbot-ble", flag.ContinueOnError)
	opts.register(fs)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "scan" {
			opts.scanSet = true
		}
	})
	if fs.NArg() == 0 {
		fs.Usage()
		return errUsage
	}

	switch fs.Arg(0) {
	case "bulb":
		return runBulb(&opts, fs.Args()[1:])
	case "bot":
		return runBot(&opts, fs.Args()[1:])
	case "plug":
		return runPlug(&opts, fs.Args()[1:])
	case "meter":
		return runMeter(&opts, fs.Args()[1:])
	case "motion":
		return runMotion(&opts, fs.Args()[1:])
	case "version":
		fmt.Println(getVersion())
		return nil
	case "help":
		fs.Usage()
		return nil
	default:
		fmt.Fprintf(os.Stderr, "unknown device: %s\n\n", fs.Arg(0))
		fs.Usage()
		return errUsage
	}
}

func getVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version // go install ...@vX.Y.Z の場合
	}
	return "dev"
}
