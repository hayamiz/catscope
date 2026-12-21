---
title: examples/codeのサンプルのためにgo vet ./...とgo test ./...が失敗する
type: chore
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

`go vet ./...`と`go test ./...`が、次のエラーで失敗する。

```
package github.com/hayamiz/catscope/examples/code: C source files not allowed when not using cgo or SWIG: sample.c
```

`examples/code/`は、#0011のコミット17a0fabで追加したプレビューの確認用のサンプルで、`sample.go`と`sample.c`が同じディレクトリにある。Goはこのディレクトリを`sample.go`のパッケージ（`github.com/hayamiz/catscope/examples/code`）として扱い、cgoを使わないパッケージに`.c`のファイルがあるとして拒む。

`CLAUDE.md`の「Code Quality」と`doc/issues/CLAUDE.md`の「Verification」は、`go vet ./...`と`go test ./...`を通すことを求めている。#0031と#0032の確認では、ルートのパッケージに絞って（`go vet .`、`go test .`）確かめた。いまGoのパッケージはルートと`examples/code`の2つだけなので、ルートに絞っても確かめる範囲は変わらない。しかし、決めた確認のコマンドがそのままでは通らない。

## Implementation Notes

### 解決方法の候補

同じ構成の小さなモジュールを作り、案1と案2のどちらでも`go vet ./...`と`go test ./...`が通ることを確かめた（2026-12-21）。

- 案1（勧め）：`examples/go.mod`を置き、`examples/`を別のモジュールにする。`./...`は入れ子のモジュールの中に入らないので、`examples/`は確かめる対象から外れる。
  - 利点：サンプルのファイルを変えない。今後`examples/`の別のディレクトリに`.go`のファイルを足しても再発しない。
  - 欠点：catscopeで`examples/`を開くと`go.mod`が一覧に出る。`examples/README.md`に理由を1行書く。
- 案2：`examples/code/sample.go`の先頭に`//go:build ignore`を付ける。
  - 利点：1行の変更で済む。
  - 欠点：プレビューで見るサンプルに、本題と関係の無い行が増える。別のディレクトリに`.go`と`.c`を同居させると再発する。
- 案3：確認のコマンドを`go vet .`と`go test .`に変える（`CLAUDE.md`と`doc/issues/CLAUDE.md`）。
  - 利点：コードを変えない。
  - 欠点：サブパッケージを作ったときに確認から漏れる。エディタ（gopls）は`examples/code`のエラーを出し続ける。
- 案4：`examples/`を`testdata/`の下に移すか、`_examples/`に名前を変える（Goは`testdata`と`_`で始まるディレクトリを無視する）。
  - 欠点：パスが変わり、`examples/README.md`や手元での使い方に影響する。

### 確認

- `go vet ./...`と`go test ./...`が通る。
- catscopeで`examples/code/`を開き、サンプルが前と同じように見える。
