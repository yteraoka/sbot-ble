package main

import (
	"github.com/yteraoka/sbot-ble/internal/motion"
	"github.com/yteraoka/sbot-ble/internal/switchbot"
)

const motionUsage = `Usage: sbot-ble motion [flags] <command> [args]

Commands:
  scan                 近くの人感センサーを探して状態を一覧表示
  status <MAC|all>     状態を表示
  watch  [MAC|all]     動きの有無・明るさが変わるたびに表示 (Ctrl+C で終了)

接続はせず、デバイスが発信しているアドバタイズから値を読みます。

Flags:
`

var motionSensor = sensor{
	kind:  deviceKind{types: motion.DeviceTypes, cmd: "motion", label: "人感センサー"},
	usage: motionUsage,
	parse: func(d *switchbot.Device) (sensorState, bool) {
		return motion.Parse(d.ServiceData)
	},
}

func runMotion(opts *options, args []string) error { return runSensor(opts, motionSensor, args) }
