// Package switchbot は SwitchBot デバイス共通の BLE 処理 (スキャン・コマンド送受信) を提供する。
//
// プロトコル仕様: https://github.com/OpenWonderLabs/SwitchBotAPI-BLE
package switchbot

import (
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

const (
	// CompanyID は SwitchBot (Wonder Labs) の Bluetooth SIG company ID。
	CompanyID = 0x0969
)

var (
	// Service Data の UUID。新しいファームウェアは 0xfd3d、古いものは 0x0d00。
	serviceDataUUIDs = []bluetooth.UUID{
		bluetooth.New16BitUUID(0xfd3d),
		bluetooth.New16BitUUID(0x0d00),
	}

	adapter = bluetooth.DefaultAdapter

	// scanFunc は OS ごとのスキャン処理。テストで差し替える。
	scanFunc = rawScan
)

// Enable は Bluetooth アダプタを有効化する。最初に一度呼ぶ。
func Enable() error {
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("アダプタ (Bluetooth) を有効化できません: %w", err)
	}
	return nil
}

// Device はスキャンで見つかった SwitchBot デバイス。
type Device struct {
	Address bluetooth.Address // 接続に使うアドレス (macOS では UUID)
	RSSI    int16
	Name    string

	// Type は Service Data 先頭バイト (bit7 を除く) のデバイス種別。未受信なら 0。
	Type byte
	// ServiceData は Service Data (UUID を除く)。
	ServiceData []byte
	// ManufacturerData は company ID 0x0969 の Manufacturer Data (company ID を除く)。
	ManufacturerData []byte
}

// MAC は Manufacturer Data 先頭 6 バイトの MAC を返す (macOS でも取得できる)。
// 取れない場合はアドレスを返す。
func (d *Device) MAC() string {
	if len(d.ManufacturerData) >= 6 {
		return net.HardwareAddr(d.ManufacturerData[0:6]).String()
	}
	return NormalizeMAC(d.Address.String())
}

// Matches は target (MAC またはアドレス) がこのデバイスを指すかを返す。
func (d *Device) Matches(target string) bool {
	t := NormalizeMAC(target)
	return t == d.MAC() || t == NormalizeMAC(d.Address.String())
}

// NormalizeMAC は MAC 表記を小文字・コロン区切りにそろえる。
func NormalizeMAC(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "-", ":"))
}

// advEvent は OS に依存しないアドバタイズ受信イベント。
type advEvent struct {
	Address          bluetooth.Address
	RSSI             int16
	Name             string
	ManufacturerData []bluetooth.ManufacturerDataElement
	ServiceData      []bluetooth.ServiceDataElement
}

// ScanOptions はスキャンの設定。
type ScanOptions struct {
	// Timeout はスキャンする最長時間。
	Timeout time.Duration
	// Filter が true を返したデバイスだけを結果に含める。nil ならすべて。
	Filter func(*Device) bool
	// Done が true を返したら Timeout 前でもスキャンを終える。
	Done func(*Device) bool
	// OnUpdate が nil でなければ、Filter を通るデバイスのアドバタイズを受信するたびに呼ぶ。
	// 呼び出し中はスキャンの内部ロックを持っているので、すぐに戻ること。
	OnUpdate func(*Device)
	// Stop が閉じられたらスキャンを終える。nil なら使わない。
	Stop <-chan struct{}
	// Debug が nil でなければ、受信した SwitchBot のアドバタイズを書き出す。
	Debug io.Writer
	// DebugAll が true なら、SwitchBot 以外のアドバタイズも Debug に書き出す。
	DebugAll bool
}

// Scan は SwitchBot デバイスを探して MAC 順に返す。
// Timeout が 0 なら、Done か Stop で止めるまで続ける。
//
// ADV_IND (Manufacturer Data) と SCAN_RSP (Service Data) は別イベントで
// 届くことがあるので、アドレスごとにまとめる。
func Scan(opts ScanOptions) ([]*Device, error) {
	var (
		mu       sync.Mutex
		found    = map[string]*Device{}
		lastDump = map[string]string{}
		// デバッグ用の集計: 受信したアドバタイズの数と送信元アドレス
		total, related = 0, 0
		addrs          = map[string]bool{}
		relCounts      = map[string]int{}
		once           sync.Once
		stopCh         = make(chan struct{})
	)
	stop := func() { once.Do(func() { close(stopCh) }) }
	if opts.Timeout > 0 {
		timer := time.AfterFunc(opts.Timeout, stop)
		defer timer.Stop()
	}
	if opts.Stop != nil {
		done := make(chan struct{})
		defer close(done)
		go func() {
			select {
			case <-opts.Stop:
				stop()
			case <-done:
			}
		}()
	}

	err := scanFunc(stopCh, func(ev advEvent) {
		var svc, mfr []byte
		isSwitchBot := false
		for _, sd := range ev.ServiceData {
			for _, u := range serviceDataUUIDs {
				if sd.UUID == u {
					svc, isSwitchBot = sd.Data, true
				}
			}
		}
		for _, md := range ev.ManufacturerData {
			if md.CompanyID == CompanyID {
				mfr, isSwitchBot = md.Data, true
			}
		}
		key := ev.Address.String()
		mu.Lock()
		defer mu.Unlock()
		total++
		addrs[key] = true
		if !isSwitchBot {
			if opts.Debug != nil && opts.DebugAll {
				d := fmt.Sprintf("name=%q other%s", ev.Name, formatAdv(ev))
				if lastDump[key] != d {
					lastDump[key] = d
					_, _ = fmt.Fprintf(opts.Debug, "[debug] %s rssi=%d %s\n", key, ev.RSSI, d)
				}
			}
			return
		}
		related++
		relCounts[key]++

		if opts.Debug != nil {
			d := fmt.Sprintf("name=%q svc=%x mfr=%x", ev.Name, svc, mfr)
			if len(svc) > 0 {
				d += fmt.Sprintf(" type=%q", svc[0]&0x7f)
			}
			if lastDump[key] != d {
				lastDump[key] = d
				_, _ = fmt.Fprintf(opts.Debug, "[debug] %s rssi=%d %s\n", key, ev.RSSI, d)
			}
		}

		dev, ok := found[key]
		if !ok {
			dev = &Device{Address: ev.Address}
			found[key] = dev
		}
		dev.RSSI = ev.RSSI
		if ev.Name != "" {
			dev.Name = ev.Name
		}
		if len(svc) > 0 {
			dev.ServiceData = append([]byte(nil), svc...)
			dev.Type = svc[0] & 0x7f
		}
		if len(mfr) > 0 {
			dev.ManufacturerData = append([]byte(nil), mfr...)
		}
		if opts.OnUpdate != nil && dev.Type != 0 && (opts.Filter == nil || opts.Filter(dev)) {
			opts.OnUpdate(dev)
		}
		if opts.Done != nil && dev.Type != 0 && opts.Done(dev) {
			stop()
		}
	})
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if opts.Debug != nil {
		_, _ = fmt.Fprintf(opts.Debug, "[debug] 受信したアドバタイズ: 全体 %d 件 (%d 台), SwitchBot %d 件 (%d 台)\n",
			total, len(addrs), related, len(relCounts))
		keys := make([]string, 0, len(relCounts))
		for k := range relCounts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			d := found[k]
			_, _ = fmt.Fprintf(opts.Debug, "[debug]   %s %s type=%q %d 件\n", k, d.MAC(), d.Type, relCounts[k])
		}
	}
	var devs []*Device
	for _, d := range found {
		if opts.Filter == nil || opts.Filter(d) {
			devs = append(devs, d)
		}
	}
	sort.Slice(devs, func(i, j int) bool { return devs[i].MAC() < devs[j].MAC() })
	return devs, nil
}

// formatAdv は SwitchBot 以外のアドバタイズの中身を " svc[uuid]=hex mfr[id]=hex" の形で返す。
func formatAdv(ev advEvent) string {
	var b strings.Builder
	for _, sd := range ev.ServiceData {
		fmt.Fprintf(&b, " svc[%s]=%x", sd.UUID, sd.Data)
	}
	for _, md := range ev.ManufacturerData {
		fmt.Fprintf(&b, " mfr[%04x]=%x", md.CompanyID, md.Data)
	}
	return b.String()
}
