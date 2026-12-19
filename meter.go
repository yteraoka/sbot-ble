package main

import (
	"github.com/yteraoka/sbot-ble/internal/meter"
	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

const meterUsage = `Usage: sbot-ble meter [flags] <command> [args]

Commands:
  scan                 近くの温湿度計を探して測定値を一覧表示
  status <MAC|all>     測定値を表示
  watch  [MAC|all]     測定値が変わるたびに表示 (Ctrl+C で終了)

対応機種: 温湿度計、温湿度計プラス、防水温湿度計、温湿度計 Pro、温湿度計 Pro CO2
接続はせず、デバイスが発信しているアドバタイズから値を読みます。

Flags:
`

var meterSensor = sensor{
	kind:  deviceKind{types: meter.DeviceTypes, cmd: "meter", label: "温湿度計"},
	usage: meterUsage,
	parse: func(d *switchbot.Device) (sensorState, bool) {
		return meter.Parse(d.Type, d.ServiceData, d.ManufacturerData)
	},
	model: func(d *switchbot.Device) string { return meter.Model(d.Type) },
}

func runMeter(opts *options, args []string) error { return runSensor(opts, meterSensor, args) }
