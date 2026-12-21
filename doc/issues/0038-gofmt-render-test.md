---
title: render_test.goがgofmtの形になっていない
type: chore
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

`gofmt -l`が`render_test.go`を挙げる。リポジトリで追跡しているGoのファイルのうち、gofmtの形になっていないのはこのファイルだけである（2026-12-21に`gofmt -l .`で確かめた）。崩れは、構造体のリテラルのフィールド名の揃え（146〜161行目の`name:`）と、行末のコメントの揃え（213〜214行目）で、#0017のコミットdb94f45（2026-04-18）で入った。

`CLAUDE.md`は「Follow standard Go conventions: `gofmt`, ...」と定めているが、確認のコマンド（`CLAUDE.md`の「Code Quality」、`doc/issues/CLAUDE.md`の「Verification」）にgofmtの検査が無いので、崩れが見逃された。リポジトリにCIは無い。

## Implementation Notes

### 解決方法の候補

- 案1：`gofmt -w render_test.go`で直す。空白だけの変更で、動作は変わらない。
- 案2（勧め）：案1に加え、確認のコマンドにgofmtの検査を足す。`CLAUDE.md`の「Code Quality」と`doc/issues/CLAUDE.md`の「Verification」に、`test -z "$(gofmt -l $(git ls-files '*.go'))"`を加える。`gofmt -l .`は`e2e/node_modules`のような追跡していないディレクトリも読むので、追跡しているファイルに絞る。
- 案3：案2に加え、コミットの前に自動で検査する仕組み（gitのpre-commitフック、またはGitHub ActionsのCI）を入れる。フックは各自の手元で入れる手間があり、CIは無いので新たに作ることになる。

### 確認

- `gofmt -l $(git ls-files '*.go')`が何も出さない。
- `go test .`が通る。
