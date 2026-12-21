---
title: リリースバイナリが動的リンクで、リリーススクリプトが作業ツリーを検査せずにタグを付ける
type: chore
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ビルドとリリース（`Makefile`、`scripts/create-release.sh`、`scripts/install.sh`）。ビルドは実際に行って確認し、スクリプトはコードの読み取りによる。

### 問題

1. 動的リンク：Linux/amd64のホストで`make build-release-linux`（`Makefile`の3行目、17〜21行目）を実行すると、CGOが有効なままビルドされる。`file`は「dynamically linked, interpreter /lib64/ld-linux-x86-64.so.2」と表示し、`ldd`は`libc.so.6`を示し、`CGO_ENABLED=1`である。バイナリはビルドホストのglibcのバージョンに依存し、muslのAlpineや古いディストリビューションでは動かない。それでもinstall.shは、あらゆるLinuxにこれを渡す。`-trimpath`もなく、バイナリの中にビルドホストのパスが11か所見つかった。
2. リリーススクリプト（`scripts/create-release.sh`の98〜103行目、181〜218行目）：クリーンな作業ツリー、ブランチ、テストとlintの合格のいずれも確認しない。バージョンの質問に「no」と答えると、`VERSION`を書き換え（`NEWS.md`も編集される）るがコミットせず、HEADにタグを付ける。つまりタグは、出荷されるバイナリと`VERSION`/`NEWS`が一致しないコミットを指す。
3. インストーラ（`scripts/install.sh`の31〜45行目）：`catscope-${OS}-arm64`とdarwinの名前を提示するが、これらはビルドされない（404になる）。最終のパスに直接ダウンロードする（転送に失敗すると壊れたバイナリが残り、実行中のcatscopeへの上書きは`ETXTBSY`になる）。チェックサムの検証もない（公開もしていない）。

### 再現と根拠

- 1はビルドして確認（`file`、`ldd`、`CGO_ENABLED=1`）。
- 2と3はコードの読み取り（likely）。

### 影響

起動しないシステムがあるリリース、再現できないタグ、壊れやすいアップグレード。

### 直し方の案

- `CGO_ENABLED=0 go build -trimpath ...`でビルドする。
- リリーススクリプトで`git diff --quiet`を要求し、`make lint test`を実行し、タグの前に`VERSION`/`NEWS`をコミットする。
- `SHA256SUMS`を公開する。`install.sh`は一時ファイルにダウンロードして検証し、`mv`する。対応しないOS/アーキテクチャは、はっきりしたメッセージで拒否する。

### 関連

- 関連ファイル：`Makefile`、`scripts/create-release.sh`、`scripts/install.sh`
- 関連チケット：#0056（自己更新とインストーラの完全性）、#0057（`toolchain`行、govulncheck）、#0009（インストール先）
- 所見の記録：frontbuild-14。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
