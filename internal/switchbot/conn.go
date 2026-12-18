package switchbot

import (
	"errors"
	"fmt"
	"time"

	"tinygo.org/x/bluetooth"
)

var (
	writeCharUUID  = mustUUID("cba20002-224d-11e6-9fb8-0002a5d5c51b")
	notifyCharUUID = mustUUID("cba20003-224d-11e6-9fb8-0002a5d5c51b")
)

func mustUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

// Request はデバイスに接続してコマンドを書き込み、通知で返ってきた応答を返す。
func Request(dev *Device, cmd []byte, timeout time.Duration) ([]byte, error) {
	conn, err := adapter.Connect(dev.Address, bluetooth.ConnectionParams{
		ConnectionTimeout: bluetooth.NewDuration(timeout),
	})
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Disconnect() }()

	services, err := conn.DiscoverServices(nil)
	if err != nil {
		return nil, fmt.Errorf("discover services: %w", err)
	}
	var writeChar, notifyChar *bluetooth.DeviceCharacteristic
	for _, s := range services {
		chars, err := s.DiscoverCharacteristics(nil)
		if err != nil {
			continue
		}
		for i := range chars {
			switch chars[i].UUID() {
			case writeCharUUID:
				writeChar = &chars[i]
			case notifyCharUUID:
				notifyChar = &chars[i]
			}
		}
	}
	if writeChar == nil || notifyChar == nil {
		return nil, errors.New("SwitchBot の characteristic が見つかりません")
	}

	resp := make(chan []byte, 1)
	if err := notifyChar.EnableNotifications(func(buf []byte) {
		select {
		case resp <- append([]byte(nil), buf...):
		default:
		}
	}); err != nil {
		return nil, fmt.Errorf("enable notifications: %w", err)
	}

	if _, err := writeChar.WriteWithoutResponse(cmd); err != nil {
		if _, err2 := writeChar.Write(cmd); err2 != nil {
			return nil, fmt.Errorf("write: %w", errors.Join(err, err2))
		}
	}

	select {
	case r := <-resp:
		return r, nil
	case <-time.After(timeout):
		return nil, errors.New("応答待ちがタイムアウトしました")
	}
}
