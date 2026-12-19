# sbot-ble

Bluetooth (BLE) で SwitchBot デバイスを直接操作するコマンドです。
SwitchBot のクラウド API やトークンは使わず、近くにあるデバイスに直接つなぎます。

現在対応しているデバイス:

- スマート電球 (Color Bulb): `sbot-ble bulb`
- ボタンを押す Bot: `sbot-ble bot`
- プラグミニ (US / JP): `sbot-ble plug`
- 温湿度計 (温湿度計 / プラス / Pro / Pro CO2 / 防水温湿度計): `sbot-ble meter`
- 人感センサー: `sbot-ble motion`

## インストール

### Homebrew (macOS / Linux)

```sh
brew install --cask yteraoka/cask/sbot-ble
```

### mise

```sh
mise use -g github:yteraoka/sbot-ble
```

### バイナリ

[Releases](https://github.com/yteraoka/sbot-ble/releases) から OS に合ったアーカイブをダウンロードしてください。Windows 版は zip です。

### ソースから

```sh
go install github.com/yteraoka/sbot-ble@latest
```

macOS 版は cgo が必要なため Mac 上でビルドしてください。Windows / Linux 版は cgo なしでクロスコンパイルできます。

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o sbot-ble.exe .
```

### 動作環境

| OS | 備考 |
|---|---|
| Windows 10 / 11 | Bluetooth LE 対応のアダプタが必要 |
| Linux | BlueZ (`bluetoothd`) が動いていること。Raspberry Pi でも動作 |
| macOS | 初回実行時に、ターミナルアプリへの Bluetooth の利用許可を求められます |

WSL2 からは Bluetooth アダプタが見えないため、Windows 用バイナリを使ってください。

## 使い方

### 電球

```sh
sbot-ble bulb scan                              # 近くの電球を一覧表示
sbot-ble bulb status all                        # 状態を取得
sbot-ble bulb on  AA:BB:CC:DD:EE:FF             # 点灯
sbot-ble bulb off all                           # 見つかった電球をすべて消灯
sbot-ble bulb toggle AA:BB:CC:DD:EE:FF          # 点灯/消灯を切り替え
sbot-ble bulb brightness AA:BB:CC:DD:EE:FF 30   # 明るさ 30%
sbot-ble bulb color AA:BB:CC:DD:EE:FF 255 0 0   # 赤 (明るさは現在の値)
sbot-ble bulb color AA:BB:CC:DD:EE:FF 0 0 255 50  # 青・明るさ 50%
sbot-ble bulb temp  AA:BB:CC:DD:EE:FF 3000 80   # 3000K・明るさ 80%
```

### Bot

```sh
sbot-ble bot scan                       # 近くの Bot を一覧表示
sbot-ble bot status all                 # バッテリー・ファームウェア・モードを取得
sbot-ble bot press AA:BB:CC:DD:EE:FF    # 押す (押すモード)
sbot-ble bot on  AA:BB:CC:DD:EE:FF      # ON にする (スイッチモード)
sbot-ble bot off AA:BB:CC:DD:EE:FF      # OFF にする (スイッチモード)
```

`press` は押すモード、`on` / `off` はスイッチモードの Bot で使います。モードは SwitchBot アプリで切り替えます。

アプリで Bot にパスワードを設定している場合は、`-password` か環境変数 `SBOT_BLE_BOT_PASSWORD` で指定します。シェルの履歴に残したくない場合は環境変数を使ってください。

```sh
SBOT_BLE_BOT_PASSWORD=xxxx sbot-ble bot press AA:BB:CC:DD:EE:FF
```

### プラグミニ

```sh
sbot-ble plug scan                      # 一覧表示 (ON/OFF・消費電力)
sbot-ble plug status all                # ON/OFF と消費電力を取得
sbot-ble plug on  AA:BB:CC:DD:EE:FF     # ON にする
sbot-ble plug off AA:BB:CC:DD:EE:FF     # OFF にする
sbot-ble plug toggle AA:BB:CC:DD:EE:FF  # ON/OFF を切り替える
```

### 温湿度計

```sh
sbot-ble meter scan                     # 測定値を一覧表示
sbot-ble meter status AA:BB:CC:DD:EE:FF # 1 台の測定値を表示
sbot-ble meter watch                    # 測定値が変わるたびに表示 (Ctrl+C で終了)
sbot-ble meter -json scan               # 1 台 1 行の JSON で出力
```

```text
AA:BB:CC:DD:EE:FF  rssi=-61  model="Meter Pro CO2"  temp=23.5°C humidity=45% co2=850ppm battery=90%
{"battery":90,"co2_ppm":850,"fahrenheit_display":false,"humidity":45,"mac":"aa:bb:cc:dd:ee:ff","model":"Meter Pro CO2","rssi":-61,"temperature_c":23.5,"time":"2026-12-19T09:00:00Z"}
```

温度は本体の表示設定 (℃ / ℉) にかかわらず ℃ で表示します。

### 人感センサー

```sh
sbot-ble motion scan                    # 状態を一覧表示
sbot-ble motion status AA:BB:CC:DD:EE:FF
sbot-ble motion watch                   # 動きの有無・明るさが変わるたびに表示 (Ctrl+C で終了)
sbot-ble motion -json watch             # JSON で出力 (ほかのプログラムに渡す用)
```

```text
AA:BB:CC:DD:EE:FF  rssi=-70  motion=yes last_motion=3s ago light=bright battery=90%
```

温湿度計と人感センサーは接続せず、デバイスが発信しているアドバタイズから値を読みます。値は数秒〜数十秒おきに更新されるため、`watch` で変化が表示されるまで少し遅れることがあります。

### 共通

`<MAC>` には `scan` で表示された MAC アドレスを指定します。`all` を指定すると、スキャンで見つかったその種類のデバイスすべてが対象になります。

### フラグ

| フラグ | 既定値 | 説明 |
|---|---|---|
| `-scan` | `5s` (`meter` と `motion` は `30s`) | スキャン時間。MAC を指定した場合は見つかった時点で打ち切ります |
| `-timeout` | `10s` | 接続・応答待ちのタイムアウト |
| `-debug` | `false` | 受信した SwitchBot のアドバタイズを stderr に表示 |
| `-debug-all` | `false` | SwitchBot 以外も含め、受信したすべてのアドバタイズを stderr に表示 |
| `-json` | `false` | 1 台 1 行の JSON で出力 (`meter` と `motion` のみ) |

フラグは `sbot-ble -scan 10s bulb scan` と `sbot-ble bulb -scan 10s scan` のどちらの位置でも指定できます。

## 見つからないとき

`-debug` を付けると、受信した SwitchBot のアドバタイズの中身が表示されます。

```sh
sbot-ble bulb -debug -scan 10s scan
```

- `[debug]` の行が出ない: SwitchBot の電波を受信できていません。Bluetooth がオンか、デバイスとの距離を確認してください
- `type=` の値でデバイスの種類がわかります
- 最後に受信数の集計が表示されます。全体の件数が 0 か極端に少なければ PC 側でスキャンできていません。全体は多いのに目的のデバイスだけ少なければ、そのデバイスの電波が届きにくい状態です
- 温湿度計や人感センサーは電池で動くため発信の間隔が長く、電球などより見つかりにくいです。見つからないときは `-scan` を長くしてください
- 目的のデバイスの MAC が出てこない: `-debug-all` で SwitchBot 以外の形式も含めて表示し、その MAC を探してください。SwitchBot 以外の形式の行には `other` と付きます

```sh
sbot-ble meter -debug-all -scan 30s scan 2>&1 | findstr /i "d1:ce"   # Windows
sbot-ble meter -debug-all -scan 30s scan 2>&1 | grep -i "d1:ce"      # Linux / macOS
```

| type | デバイス |
|---|---|
| `u` `U` | 電球 |
| `H` | Bot |
| `g` `G` `j` `J` | プラグミニ |
| `T` `t` `i` `I` `w` `W` `4` `5` `\x14` `\x15` | 温湿度計 |
| `S` `s` | 人感センサー |

## セキュリティ上の注意

SwitchBot の電球と、パスワードを設定していない Bot は、BLE での操作に認証がありません。電波が届く範囲にいれば誰でも操作できます。Bot は SwitchBot アプリでパスワードを設定できます。

## 実装メモ

- プロトコル仕様: [OpenWonderLabs/SwitchBotAPI-BLE](https://github.com/OpenWonderLabs/SwitchBotAPI-BLE)
- BLE ライブラリ: [tinygo.org/x/bluetooth](https://github.com/tinygo-org/bluetooth)
- Windows ではライブラリが Service Data を返さないため、スキャンだけ WinRT の `BluetoothLEAdvertisementWatcher` を直接使っています (`internal/switchbot/scan_windows.go`)
- Bot のパスワード付きコマンドの形式 (`57 1x` + パスワードの CRC32) は公式ドキュメントに記載がないため、pySwitchbot に合わせています
- プラグミニの消費電力の単位と Wi-Fi の電波強度の符号は公式ドキュメントに記載がないため、pySwitchbot と同じく 0.1W 単位・負の dBm として扱っています。`toggle` のコマンドも公式ドキュメントの表が崩れているため、表から読み取った値 (pySwitchbot と同じ) を使っています
- 温湿度計の 0℃ 未満の温度の表し方 (符号と小数部の組み合わせ) は公式ドキュメントに記載がないため、pySwitchbot に合わせています
- 色温度コマンドの値の表し方は公式ドキュメントに記載がないため、[pySwitchbot](https://github.com/sblibs/pySwitchbot) に合わせて kelvin を 2 バイト big endian で送っています

## License

MIT
