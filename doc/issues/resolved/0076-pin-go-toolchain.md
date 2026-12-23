---
title: ビルドに使うGoの版がリポジトリで決まらず、手元のGoや環境変数に左右される
type: chore
priority: medium
status: resolved
created: 2026-12-23
updated: 2026-12-23
---

## Description

### 背景

2026-12-23に#0042・#0057・#0074の修正をレビューした際、ユーザーから二つのことがあった。一つは「Goの版は何で決まっているか（Ubuntuのパッケージか）」という問いで、もう一つは「pythonのvenvのように、指定の版のGoを持ってビルドしたい」という要望である。

調べた結果は次のとおり。

- このワークスペースの`go`はUbuntuのパッケージではない。コンテナのイメージが公式の配布物を`/usr/local/go`に展開したもので、版はgo1.26.5である。
- Go 1.21以降の`go`は、go.modの`go`行・`toolchain`行と環境変数`GOTOOLCHAIN`（既定は`auto`）を見る。手元の版より新しい版が要るときは、その版を自動で取得し、チェックサムを照合して、モジュールキャッシュから使う。

### 問題

- go.modは`go 1.26.0`（ソースからビルドするのに要る最低の版）だけを書き、`toolchain`行が無い。そのため、ビルドには手元の`go`がそのまま使われる。このワークスペースのgo1.26.5には、go1.26.6〜1.26.12で直った標準ライブラリの脆弱性が残る（govulncheckで、到達する勧告が24件）。
- リリースでは、#0074のcreate-release.shが手元の版を同じマイナー版の最新のパッチ版と比べ、古ければ警告して`GOTOOLCHAIN=go1.X.Y make release`を案内する。この指定を忘れると、古い版でビルドしうる。開発時の`make build`、`go test`、e2eのテストのサーバのビルドは、手元の版のままである。

### 直し方

- go.modに`toolchain go1.27.5`を書く。go1.27.5は、2026-12-23時点でgo.devの一覧にある最新の安定版である（安定版はgo1.27.5とgo1.26.12）。`go`行（`go 1.26.0`）は変えない。
- これで、make、`go build`、`go test`、エディタ（gopls）、e2eのテストのサーバのビルドが、すべてgo1.27.5を使う（手元の版のほうが新しいときは手元の版）。
- create-release.shの案内と、DEVELOPMENT.mdのリリースの手順を、`toolchain`行を上げる手順（`go get toolchain@go1.X.Y`）に直す。

### 関連

- 関連ファイル：`go.mod`、`scripts/create-release.sh`、`DEVELOPMENT.md`
- 関連チケット：#0057（`toolchain`行を足さないとした決定）、#0074（リリーススクリプトのGoの版の検査）、#0025（CLAUDE.mdのGoの版）、#0075（開発コンテナのGoの版）

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 3 (go.mod, scripts/create-release.sh, DEVELOPMENT.md)
- Fix strategy: in-place
- Notes: 方式と版はユーザーが決めた（Implementation Notesの決定事項）。変更は数行で、ビルドの設定と文書だけに及ぶ。

## Implementation Notes

### 決定事項（2026-12-23）

1. 方式：go.modに`toolchain`行を書く。採らなかった案は二つある。一つはMakefileで`GOTOOLCHAIN`を固定する案で、make経由のビルドにしか効かない。もう一つはワークスペースの中に公式の配布物を展開する案で、ダウンロードと照合のスクリプトを自前で持つことになる。`toolchain`行はGoに標準の仕組みで、変更が1行で済み、makeを通さないビルドやエディタにも効く。処理系の置き場所は、ワークスペースの外のモジュールキャッシュになる。
2. 版：go1.27.5（最新の安定版）。go1.26系の保守は、次のGo 1.28が出る2027年2月ごろに終わる見込みなので、go1.26.12にはしない。
3. #0057の決定事項5（`toolchain`行は足さない）を変える。#0057で挙げた点は残る。初回のビルドでは版のダウンロード（ネットワークと約250MB）が起こり、パッチ版を上げるたびにgo.modの更新が要る。

## Resolution

- `go.mod`：`go get toolchain@go1.27.5`で`toolchain go1.27.5`を加えた。`go`行（`go 1.26.0`）は変えていない。リポジトリの中の`go version`はgo1.27.5になる（手元のgo1.26.5から自動で切り替わる）。
- `scripts/create-release.sh`：Goの版の検査の説明を、`toolchain`行が選んだ版を確かめるという内容に直した。使っている版が最新のパッチ版より古いときの案内を、`GOTOOLCHAIN=go1.X.Y make release`から`go get toolchain@go1.X.Y`（go.modを上げてコミットし、pushする）に変えた。検査の仕組みは#0074のまま。
- `DEVELOPMENT.md`：「Go Toolchain」の節を加え、`toolchain`行と`go`行の役割、自動の取得、オフラインや`GOTOOLCHAIN=local`のときの挙動を書いた。リリースの前の手順4を、`toolchain`行を最新のパッチ版にする手順に直した。
- 利用者から見える挙動は変わらないため、doc/SPEC.mdは変えていない。
- 確認（go1.27.5で実行）：`make lint`、`go test ./...`、`make tidy-check`、`make vuln`（govulncheckは「No vulnerabilities found.」）、e2eテスト105件がすべて通った。e2eのテストのサーバのバイナリは`go version ./catscope`でgo1.27.5だった。リリーススクリプトの検査の部分を単独で実行し、go1.27.5では通ること、`GOTOOLCHAIN=go1.27.4`では警告して`go get toolchain@go1.27.5`を案内し、noで止まることを確かめた。
- 残る点：CLAUDE.mdの「Go 1.22+」は#0025、`.devcontainer/Dockerfile`のGo 1.23.6は#0075で扱う。ワークスペースのコンテナのイメージ（catscopeの外）のGoを最新の安定版にすることは、そのイメージを管理するセッションに依頼した。
