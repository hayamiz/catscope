---
title: golang.org/x/net v0.26.0に到達可能な既知の脆弱性があり、go.modも整理されていない
type: chore
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：依存関係（`go.mod`、`go.sum`）。HTTP担当、Go品質担当、フロントエンド・ビルド担当が、それぞれ`govulncheck`や`go mod tidy`で確認した。

### 問題

1. `go.mod`の17行目が`golang.org/x/net v0.26.0 // indirect`で、約2年半前のバージョンである。
2. `go.mod`は`go mod tidy`されていない。chroma、goldmark、bluemondayは`render.go`が直接importしているのに`// indirect`と記されている（11〜16行目）。`go mod tidy`は`go.mod`を変更し、`go.sum`にも`alecthomas/assert`、`repr`、`hexops/gotextdiff`のエントリを足す。
3. 非推奨の依存と未使用コード：`nhooyr.io/websocket`は`github.com/coder/websocket`に移行済みで非推奨（staticcheck SA1019。import pathを変えるだけの置き換え）。`mimetype.go`の`imageExtensions`、`isImageFile`は未使用（`deadcode`で確認）、`isTextFile`はテストからしか使われず、そのコメントは別の変数に付いている。`upload.go`の22行目の`defaultMaxUploadSize`は未使用（既定値は`main.go`の38行目の文字列`"100MB"`）。`converter.go`の15行目は`convert`だけを確認するが`identify`も実行しており、ImageMagick 7は`magick`しか入れない。
4. `toolchain`行がないため、リリースはインストール済みのGoでビルドされる。

### 再現と根拠

- `govulncheck`（`golang.org/x/vuln/cmd/govulncheck@latest ./...`。コピーで実行）：「Your code is affected by 25 vulnerabilities from 1 module and the Go standard library」。
  - **GO-2025-3595**（`golang.org/x/net/html`のトークナイザ。ウェブページ生成時の不適切な無害化。修正はx/net v0.38.0）が到達可能。呼び出しの経路は`render.go:93 renderMarkdown -> bluemonday.Policy.Sanitize -> html.Tokenizer.Next`で、信頼できないMarkdownのXSSサニタイザが依存するトークナイザである。bluemondayのUGCポリシーを通したサニタイザ回避になるかどうかは、テストしていない（推測の域を出ない）。
  - 他のx/netの勧告（v0.57.0〜v0.64.0で修正）は、`updater.go:38 http.Get`経由で到達可能。
  - 残りの到達可能な24件は、レビューに使ったローカルのGoツールチェーンgo1.26.5の標準ライブラリ由来である（修正はgo1.26.6〜1.26.12。例：「HTTP/1 server crash due to MaxBytesReader header race」、「Lack of limit on size of parsed Range headers」、`html/template`の修正3件、`net/http`、`crypto/tls`）。これらは、リリースをビルドするツールチェーンに依存し、リリースのビルドに使うツールチェーンは確認していない。
- `go mod verify`はすべてのモジュールが検証済み。`staticcheck ./...`でU1000とSA1019、`deadcode .`で`isTextFile`と`isImageFile`が報告された。

### 影響

- GO-2025-3595は、Markdownのプレビュー（`/render`）でサニタイザを通る経路にある。悪用の可否は未確認。標準ライブラリの勧告は、ビルドに使うGoのバージョンしだいで、`net/http`などの修正を含むため、リリースの安全性に関わる。

### 直し方の案

- `go get golang.org/x/net@latest && go mod tidy`を実行し、リリースは最新のパッチバージョンのGoでビルドする（`toolchain`ディレクティブを追加する）。
- `make lint`またはCIに、`govulncheck`と`go mod tidy`の差分の検査を加える。
- `nhooyr.io/websocket`を`github.com/coder/websocket`に置き換えるか、現状維持するかを決める。未使用コードを削除する。
- なお、更新後は`go test ./...`とe2eテストで退行がないことを確認する。

### 関連

- 関連ファイル：`go.mod`、`go.sum`、`render.go`、`mimetype.go`、`upload.go`、`converter.go`、`Makefile`
- 関連チケット：#0056（自己更新）、#0074（リリースビルド）、#0025（`go.mod`のGoバージョンの記載）
- 所見の記録：http-7、goquality-15、frontbuild-13。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`、`goquality.md`、`frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
