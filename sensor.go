package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

// sensorState はアドバタイズから読み取ったセンサーの状態。
type sensorState interface {
	String() string
	// Key は watch で「値が変わったか」を判定するための文字列。
	Key() string
}

// sensor は接続せずにアドバタイズを読むだけのデバイス (温湿度計・人感センサー)。
type sensor struct {
	kind  deviceKind
	usage string
	// parse はデバイスの状態を読む。まだ必要なデータが届いていなければ false。
	parse func(*switchbot.Device) (sensorState, bool)
	// model は機種名を返す。nil なら表示しない。
	model func(*switchbot.Device) string
}

// sensorScan はセンサーの既定のスキャン時間。電池で動くセンサーは発信の間隔が長く、
// 5 秒では取りこぼすことが多いので長めにする。MAC を指定すれば値が読めた時点で終わる。
const sensorScan = 30 * time.Second

func runSensor(opts *options, s sensor, args []string) error {
	if !opts.scanSet {
		opts.scan = sensorScan
	}
	fs := flag.NewFlagSet("sbot-ble "+s.kind.cmd, flag.ContinueOnError)
	opts.register(fs)
	jsonOut := fs.Bool("json", false, "1 台 1 行の JSON で出力")
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), s.usage)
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
	out := sensorPrinter{s: s, json: *jsonOut, w: os.Stdout}

	switch {
	case args[0] == "scan" && len(args) == 1:
		return s.scan(opts, "all", out)
	case args[0] == "status" && len(args) == 2:
		return s.scan(opts, args[1], out)
	case args[0] == "watch" && len(args) <= 2:
		target := "all"
		if len(args) == 2 {
			target = args[1]
		}
		return s.watch(opts, target, out)
	default:
		fs.Usage()
		return errUsage
	}
}

func (s sensor) matches(target string) func(*switchbot.Device) bool {
	return func(d *switchbot.Device) bool {
		return s.kind.is(d) && (target == "all" || d.Matches(target))
	}
}

// scan は -scan の時間だけ受信して、target (MAC または "all") の状態を表示する。
func (s sensor) scan(opts *options, target string, out sensorPrinter) error {
	if err := switchbot.Enable(); err != nil {
		return err
	}
	match := s.matches(target)
	so := switchbot.ScanOptions{
		Timeout:  opts.scan,
		Filter:   match,
		Debug:    opts.debugWriter(),
		DebugAll: opts.debugAll,
	}
	if target != "all" {
		// 目的のデバイスの値が読めたらすぐ打ち切る
		so.Done = func(d *switchbot.Device) bool {
			_, ok := s.parse(d)
			return match(d) && ok
		}
	}
	devs, err := switchbot.Scan(so)
	if err != nil {
		return err
	}
	if len(devs) == 0 {
		if target == "all" {
			return fmt.Errorf("%sが見つかりませんでした (-debug で受信内容を確認できます)", s.kind.label)
		}
		return fmt.Errorf("対象の%sが見つかりません: %s (先に \"sbot-ble %s scan\" で確認してください)",
			s.kind.label, target, s.kind.cmd)
	}
	for _, d := range devs {
		out.print(d)
	}
	return nil
}

// watch は Ctrl+C で止めるまで受信を続け、状態が変わるたびに表示する。
func (s sensor) watch(opts *options, target string, out sensorPrinter) error {
	if err := switchbot.Enable(); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	last := map[string]string{} // MAC → Key
	if !out.json {
		fmt.Fprintf(os.Stderr, "%sの状態を監視しています (Ctrl+C で終了)\n", s.kind.label)
	}
	_, err := switchbot.Scan(switchbot.ScanOptions{
		Filter:   s.matches(target),
		Debug:    opts.debugWriter(),
		DebugAll: opts.debugAll,
		Stop:     ctx.Done(),
		OnUpdate: func(d *switchbot.Device) {
			st, ok := s.parse(d)
			if !ok || last[d.MAC()] == st.Key() {
				return
			}
			last[d.MAC()] = st.Key()
			out.print(d)
		},
	})
	return err
}

// sensorPrinter は 1 台分の状態をテキストか JSON で表示する。
type sensorPrinter struct {
	s    sensor
	json bool
	w    io.Writer
	now  func() time.Time // テスト用。nil なら time.Now
}

func (p sensorPrinter) print(d *switchbot.Device) {
	now := time.Now
	if p.now != nil {
		now = p.now
	}
	st, ok := p.s.parse(d)
	model := ""
	if p.s.model != nil {
		model = p.s.model(d)
	}

	if p.json {
		rec := map[string]any{
			"time": now().Format(time.RFC3339),
			"mac":  d.MAC(),
			"rssi": d.RSSI,
		}
		if model != "" {
			rec["model"] = model
		}
		if ok {
			// 状態のフィールドを同じ階層に並べる
			b, _ := json.Marshal(st)
			var fields map[string]any
			if json.Unmarshal(b, &fields) == nil {
				for k, v := range fields {
					rec[k] = v
				}
			}
		}
		b, _ := json.Marshal(rec)
		_, _ = fmt.Fprintln(p.w, string(b))
		return
	}

	state := "(まだ値を受信していません)"
	if ok {
		state = st.String()
	}
	if model != "" {
		state = fmt.Sprintf("model=%q  %s", model, state)
	}
	_, _ = fmt.Fprintln(p.w, scanLine(d, state))
}
