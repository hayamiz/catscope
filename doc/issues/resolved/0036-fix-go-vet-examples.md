---
title: examples/codeのサンプルのためにgo vet ./...とgo test ./...が失敗する
type: chore
priority: medium
status: resolved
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

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 2 (examples/go.mod（新規）, examples/README.md)
- Fix strategy: in-place
- Notes: リポジトリの中で、`examples/`がルートのモジュールに含まれることに頼るコード、テスト、e2e、`Makefile`は無く、勧めの案1の影響は小さい。サンプルを変えず再発もしない案1より良い案は見当たらないので、案1で進める。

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

### トリアージ（2026-12-21）

案1で進める。

- `examples/`を参照するGoのコード、テスト、e2e、`Makefile`、`.gitignore`は無い。
- `examples/code/sample.go`は`package main`で、標準ライブラリしかimportしない。入れ子のモジュールにしても、`require`と`go.sum`は要らない。
- `CLAUDE.md`、`doc/issues/CLAUDE.md`、`Makefile`（`make vet`、`make test`）はすでに`./...`を使っているので、案1なら変えなくてよい。

### 実装の手順

1. `examples/go.mod`を作る。中身は`module github.com/hayamiz/catscope/examples`と、ルートの`go.mod`と同じ`go 1.25.0`。
2. `examples/README.md`の末尾に、`go.mod`を置いた理由を英語で1行書く（`code/sample.go`と`code/sample.c`が同居すると、ルートのモジュールで`go vet ./...`が失敗するため、`examples/`を別のモジュールにしている）。

### 確認

- `go vet ./...`と`go test ./...`が通る。
- catscopeで`examples/code/`を開き、サンプルが前と同じように見える。

## Resolution

`examples/`を独立したGoモジュールにして、ルートモジュールの`go vet ./...`と`go test ./...`が`examples/code/`を対象にしないようにした。

変更したファイル：
- `examples/go.mod`（新規）：`module github.com/hayamiz/catscope/examples`と`go 1.25.0`
- `examples/README.md`：末尾に`## Go Module`節を追加し、`go.mod`を置いた理由を英語で1行書いた

確認：
- 修正前に`go vet ./...`を実行し、`C source files not allowed when not using cgo or SWIG: sample.c`で失敗することを確認した
- 修正後に`go vet ./...`、`go test ./...`、`go build ./...`がすべて通った
- `gofmt -l`は`render_test.go`のみを列挙した（チケット#0038で扱う既知の問題）
- `examples/code/`のサンプルファイルは変更していない（`git status`で確認）
- `cd examples && go vet ./...`は同じ理由で失敗するが、ルートからは対象外になったため許容する

Goコードは変更していないため、Goのテストは追加していない。修正前後の`go vet ./...`の結果がそのまま回帰確認になる。
