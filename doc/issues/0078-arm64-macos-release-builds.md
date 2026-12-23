---
title: リリースがlinux/amd64のバイナリしか作らず、arm64のLinuxとmacOSではソースからのビルドが要る
type: feature
priority: low
status: open
created: 2026-12-23
updated: 2026-12-23
---

## Description

### 背景

#0074（リリースとインストーラの堅牢化）の調査で見つかった。修正前のinstall.shは、arm64とmacOS（darwin）のバイナリ名を示していたが、そのバイナリはビルドされておらず、ダウンロードは404になっていた。#0074の決定事項1で、install.shはlinux/amd64以外をはっきりしたメッセージで拒否することにし、ビルドと公開は別のチケットに切り出した。2026-12-23の#0042・#0057・#0074のレビューで、取り込んだ後にこのチケットを作ると決めた。

### 問題

- `Makefile`の`build-release-linux`はlinux/amd64だけをビルドする。create-release.sh（246行目付近）が公開するのは`catscope-linux-amd64`と`SHA256SUMS`だけである。
- `scripts/install.sh`はlinux/amd64以外を拒否する。arm64のLinuxやmacOSの利用者は、ソースからビルドするしかない（doc/SPEC.mdの16行目と936行目は「Linux amd64のみ」と記す）。
- `updater.go`の`--system-update`は、`catscope-linux-amd64`のURL（14行目の`releaseURL`）を直接取得し、`/proc/<PID>/exe`で自分のパスを求める。コードから判断すると、linux/arm64でソースからビルドしたcatscopeで実行すると、amd64のバイナリで置き換わって動かなくなる。macOSでは`/proc`が無いので失敗する（どちらも実機では確かめていない）。

### 直し方の案

- 対象を決める（linux/arm64、darwin/arm64、darwin/amd64のどれを入れるか）。
- `Makefile`にクロスビルドの対象を加える（`CGO_ENABLED=0`、`-trimpath`）。create-release.shで各バイナリを`SHA256SUMS`に含めて公開する。静的リンクの確認（`file`か`ldd`）はLinuxのバイナリだけに当てる。
- install.shで、`uname -s`と`uname -m`からバイナリ名を選び、対象の環境だけを受け付ける。
- `updater.go`で、`releaseURL`を`runtime.GOOS`と`runtime.GOARCH`から作る。対象外の環境では、置き換える前にはっきりしたエラーで止める。macOSで実行中のバイナリのパスを求める方法（`os.Executable`など）も要る。
- macOSでは、署名していないバイナリがGatekeeperに止められる（ダウンロードしたファイルの隔離属性）。その扱いを決める。
- 実機で確かめられない環境をどう確かめるかを決める。

### 決めること

- 対象とするOSとアーキテクチャ。
- macOS向けに署名と公証（notarization）をするか。

### 関連

- 関連ファイル：`Makefile`、`scripts/create-release.sh`、`scripts/install.sh`、`updater.go`、`main.go`、`doc/SPEC.md`、`DEVELOPMENT.md`
- 関連チケット：#0074（切り出した元）、#0056（自己更新とインストーラの完全性）、#0009（インストール先）
