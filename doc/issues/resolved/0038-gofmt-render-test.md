---
title: render_test.goがgofmtの形になっていない
type: chore
priority: low
status: resolved
created: 2026-12-21
updated: 2026-12-21
---

## Description

`gofmt -l`が`render_test.go`を挙げる。リポジトリで追跡しているGoのファイルのうち、gofmtの形になっていないのはこのファイルだけである（2026-12-21に`gofmt -l .`で確かめた）。崩れは空白だけで、構造体のリテラルのフィールド名の揃え（146〜161行目の`name:`）、行末のコメントの揃え（213〜214行目と221〜222行目）、構造体のフィールドの宣言の揃え（283〜285行目）の4か所にある。#0017のコミットdb94f45（2026-04-18）で入った。

`CLAUDE.md`は「Follow standard Go conventions: `gofmt`, ...」と定めている。`Makefile`には形の検査（`make fmt`。`gofmt -l .`を使う）と、`go vet`と合わせた`make lint`があり、`DEVELOPMENT.md`にも載っている。しかし、コミットの前の確認の手順（`CLAUDE.md`の「Code Quality」、`doc/issues/CLAUDE.md`の「Verification」）には形の検査が入っていないので、崩れが見逃された。リポジトリにCIは無い。

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 3 (render_test.go, CLAUDE.md, doc/issues/CLAUDE.md)
- Fix strategy: in-place
- Notes: 崩れは空白だけで、`gofmt -w render_test.go`で直り、動作は変わらない。利用者の決定（2026-12-21）により、案2の`make lint`の手順への追記も合わせて行う。`make lint`は`go vet ./...`を含むので、#0036の後に行う。

## Implementation Notes

### 解決方法の候補

- 案1：`gofmt -w render_test.go`で直す。空白だけの変更で、動作は変わらない。4か所とも直る。
- 案2：案1に加え、確認の手順に形の検査を足す。`CLAUDE.md`の「Code Quality」と`doc/issues/CLAUDE.md`の「Verification」に、既存の`make lint`（または`make fmt`）を加える。`make fmt`の`gofmt -l .`は`e2e/node_modules`のような追跡していないディレクトリも読むが、いまそこに`.go`のファイルは無い。なお、`make lint`は`go vet ./...`も走らせるので、#0036を直すまでは失敗する。
- 案3：案2に加え、コミットの前に自動で検査する仕組み（gitのpre-commitフック、またはGitHub ActionsのCI）を入れる。フックは各自の手元で入れる手間があり、CIは無いので新たに作ることになる。

### トリアージ（2026-12-21）

- 案3（pre-commitフックやCIを新たに作る）は、今回の対象から外す。

### 決定（2026-12-21）

- 案2で進める。`render_test.go`をgofmtで直し、`CLAUDE.md`の「Code Quality」と`doc/issues/CLAUDE.md`の「Verification」に、既存の`make lint`（`go vet ./...`とgofmtの検査）を加える（利用者の指示「make lint も一緒におねがいします」）。
- `make lint`は`go vet ./...`を含むので、#0036を直した後に行い、`make lint`が通ることを確かめる。

### 確認

- `make lint`が通る（#0036の後）。
- `gofmt -l $(git ls-files '*.go')`が何も出さない。
- `go test .`が通る。

## Resolution

方針は案2（`render_test.go`の整形と、`make lint`のチェックリストへの追加）。

- `render_test.go`：`gofmt -w`で整形した（11行の空白のみの変更。`git diff -w`は空）。
- `CLAUDE.md`（Code Quality）：「Run `go vet ./...` before committing」の項目を、`make lint`（`go vet ./...`とgofmtチェック）を実行するよう書き換えた。
- `doc/issues/CLAUDE.md`（Verification）：`go vet ./...`の行を`make lint   # go vet ./... and gofmt check`に置き換えた。
- 仕様変更なし。テストの追加なし（空白とドキュメントのみの変更）。

検証：

- 修正前の`make lint`：`render_test.go`を報告して失敗した（`make: *** [Makefile:27: fmt] Error 1`）。
- 修正後の`make lint`：成功した（終了コード0）。
- `gofmt -l $(git ls-files '*.go')`：何も出力しなかった。
- `go test ./...`：成功した。
