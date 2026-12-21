---
title: pretty-printを既定でオンにし、プログラミング言語の拡張子を追加する
type: enhancement
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

pretty-print（レンダリング切り替え）機能について、関連する2つの変更を行う。

### 背景

pretty-printモードは、`/render/`エンドポイントによってソースコードファイルをシンタックスハイライト付きで表示する。既定でオンにすると、多くのユーザーがコードを整形された形で見ることを期待するため、導入直後の使い勝手が良くなる。拡張子の一覧は、開発サーバでよく見かける主要なプログラミング言語を網羅できる程度に広くする。

renderエンドポイントは、あらゆるテキストファイルのハイライトにすでに対応している。したがって`RENDERABLE_EXTENSIONS`に拡張子を加えると、それらのファイル種別で切り替えボタンが有効になり、既定のレンダリングが行われるようになる。

### 1. pretty-printを既定でオンにする

現在、`PreviewWindow`では`prettyMode`の既定値が`false`である。これを`true`にして、レンダリング可能なファイルを最初に開いたときからpretty-printモードで表示する。ユーザーは既存のボタンで引き続きオフに切り替えられる。

### 2. 不足しているプログラミング言語の拡張子を`RENDERABLE_EXTENSIONS`に追加する

`frontend/js/app.js`の現在の一覧は次のとおり。

```
.md, .json, .yaml, .yml,
.go, .py, .js, .c, .sql, .css, .html, .xml,
.toml, .log, .txt, .csv, .tsv
```

**必ず追加するもの**（ユーザーの要望）：
- `.cpp`、`.hpp` — C++
- `.h` — C/C++のヘッダ

**追加を提案するもの**（ユーザーの確認待ち）：

#### システムプログラミング／コンパイル言語
- `.rs` — Rust
- `.zig` — Zig
- `.nim` — Nim
- `.cr` — Crystal
- `.odin` — Odin
- `.jai` — Jai
- `.hare` — Hare
- `.c3` — C3
- `.d` — D
- `.ada`、`.adb`、`.ads` — Ada
- `.f90`、`.f95`、`.f03`、`.f08` — 現代的なFortran
- `.swift` — Swift
- `.m` — Objective-C
- `.mm` — Objective-C++
- `.java` — Java
- `.cs` — C#
- `.kt`、`.kts` — Kotlin
- `.scala` — Scala
- `.dart` — Dart
- `.v` — V / Vlang

#### スクリプト／動的言語
- `.ts`、`.tsx`、`.jsx` — TypeScript / React JSX
- `.rb` — Ruby
- `.php` — PHP
- `.pl`、`.pm` — Perl
- `.lua` — Lua
- `.r`、`.R` — R
- `.jl` — Julia
- `.sh`、`.bash`、`.zsh` — シェルスクリプト
- `.ps1` — PowerShell
- `.fish` — Fishシェル

#### 関数型言語
- `.hs` — Haskell
- `.ml`、`.mli` — OCaml
- `.fs`、`.fsi`、`.fsx` — F#
- `.ex`、`.exs` — Elixir
- `.erl`、`.hrl` — Erlang
- `.clj`、`.cljs`、`.cljc` — Clojure
- `.lisp`、`.cl` — Common Lisp
- `.scm`、`.ss` — Scheme
- `.rkt` — Racket
- `.el` — Emacs Lisp
- `.gleam` — Gleam

#### WebAssembly／低レベル中間表現
- `.wat`、`.wast` — WebAssemblyテキスト形式
- `.ll` — LLVM IR
- `.s`、`.S`、`.asm` — アセンブリ

#### 設定／インフラ／データ
- `.tf`、`.hcl` — Terraform / HCL
- `.proto` — Protocol Buffers
- `.graphql`、`.gql` — GraphQL
- `.dockerfile` — Dockerfile
- `.mk` — Make
- `.cmake` — CMake
- `.nix` — Nix
- `.dhall` — Dhall
- `.jsonnet`、`.libsonnet` — Jsonnet
- `.ron` — RON（Rusty Object Notation）

#### エディタ／ツール
- `.vim` — Vimスクリプト
