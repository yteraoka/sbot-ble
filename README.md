# sbot-ble

Bluetooth (BLE) で SwitchBot デバイスを直接操作するコマンドです。
SwitchBot のクラウド API やトークンは使わず、近くにあるデバイスに直接つなぎます。

現在対応しているデバイス:

- スマート電球 (Color Bulb): `sbot-ble bulb`
- ボタンを押す Bot: `sbot-ble bot`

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

### 共通

`<MAC>` には `scan` で表示された MAC アドレスを指定します。`all` を指定すると、スキャンで見つかった電球すべてが対象になります。

### フラグ

| フラグ | 既定値 | 説明 |
|---|---|---|
| `-scan` | `5s` | スキャン時間。MAC を指定した場合は見つかった時点で打ち切ります |
| `-timeout` | `10s` | 接続・応答待ちのタイムアウト |
| `-debug` | `false` | 受信した SwitchBot のアドバタイズを stderr に表示 |

フラグは `sbot-ble -scan 10s bulb scan` と `sbot-ble bulb -scan 10s scan` のどちらの位置でも指定できます。

## 見つからないとき

`-debug` を付けると、受信した SwitchBot のアドバタイズの中身が表示されます。

```sh
sbot-ble bulb -debug -scan 10s scan
```

- `[debug]` の行が出ない: SwitchBot の電波を受信できていません。Bluetooth がオンか、デバイスとの距離を確認してください
- `type='u'` の行があれば Color Bulb、`type='H'` の行があれば Bot です

## セキュリティ上の注意

SwitchBot の電球と、パスワードを設定していない Bot は、BLE での操作に認証がありません。電波が届く範囲にいれば誰でも操作できます。Bot は SwitchBot アプリでパスワードを設定できます。

## 実装メモ

- プロトコル仕様: [OpenWonderLabs/SwitchBotAPI-BLE](https://github.com/OpenWonderLabs/SwitchBotAPI-BLE/blob/latest/devicetypes/colorbulb.md)
- BLE ライブラリ: [tinygo.org/x/bluetooth](https://github.com/tinygo-org/bluetooth)
- Windows ではライブラリが Service Data を返さないため、スキャンだけ WinRT の `BluetoothLEAdvertisementWatcher` を直接使っています (`internal/switchbot/scan_windows.go`)
- Bot のパスワード付きコマンドの形式 (`57 1x` + パスワードの CRC32) は公式ドキュメントに記載がないため、pySwitchbot に合わせています
- 色温度コマンドの値の表し方は公式ドキュメントに記載がないため、[pySwitchbot](https://github.com/sblibs/pySwitchbot) に合わせて kelvin を 2 バイト big endian で送っています

## License

MIT
