---
title: GFM拡張が未設定のため、pretty-printモードでMarkdownの表が描画されない
type: bug
priority: high
status: resolved
created: 2026-04-18
updated: 2026-04-18
---

## Description

Markdownファイルをpretty-printモード（`/render/`エンドポイント経由）で表示すると、パイプ区切りの表がHTMLの`<table>`要素として描画されず、崩れたプレーンテキストになる。同じMarkdownは、VSCodeなどGFM対応のエディタでは正しく描画される。

### 再現手順

1. catscopeで`examples/text/sample.md`を開く。
2. pretty-printモードをオンにする。
3. 冒頭付近の「Components」表が、表にならず崩れたテキストとして表示されることを確認する。

**期待する動作**：表が、見出しと行を持つ正しいHTMLの表として描画される。

**実際の動作**：表のマークアップが、パイプとハイフンが見えたままプレーンテキストとして出力される。

### 背景

根本原因は`render.go:25`にある。

```go
md := goldmark.New()
```

`goldmark.New()`が作るMarkdownパーサは、CommonMark仕様だけを扱う。GFM（GitHub Flavored Markdown）の表はCommonMarkに含まれず、GFM拡張が必要である。goldmarkは`github.com/yuin/goldmark/extension`パッケージでこれに対応しているが、現在この拡張は有効になっていない。

修正は、goldmarkにGFM拡張を設定することである。goldmarkには、表だけの`extension.Table`と、表・取り消し線・自動リンク・タスクリストを含むGFM全体の`extension.GFM`がある。実際のMarkdownの大半はGFMの慣習に従っているため、GFM全体を有効にするのが望ましい。

### 関係するファイル

- `render.go` — goldmarkの初期化（25行目）
- `doc/SPEC.md` — サポートするMarkdownの方言がGFMであることを記載する

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Notes: 確認済み。`render.go:25`でgoldmarkが拡張なし（`goldmark.New()`）で初期化されている。修正は3行の変更で、`github.com/yuin/goldmark/extension`をimportし、`goldmark.WithExtensions(extension.GFM)`を加える。`extension`パッケージは`go.mod`にすでにあるgoldmarkモジュール（v1.8.2、indirect）に含まれるため、新しい依存は不要である。`wrapHTML()`関数にはすでに表のスタイル（141〜143行目）が含まれており、GFM対応は当初から意図されていたと考えられる。`examples/text/sample.md`にパイプ形式の表（7〜12行目）があり、修正の確認に使える。GFM全体を有効にしても、表・取り消し線・自動リンク・タスクリストが加わるだけで、互換性を損なう変更はない。（2026-04-18時点のトリアージ）

## Implementation Notes

### 必要な変更

```go
import "github.com/yuin/goldmark/extension"

md := goldmark.New(
    goldmark.WithExtensions(extension.GFM),
)
```

`extension`パッケージは、`go.mod`にすでにあるgoldmarkモジュールの一部であり、新しい依存は不要である。

## Resolution

goldmarkのMarkdownレンダラでGFM（GitHub Flavored Markdown）拡張を有効にして修正した。`render.go`で`goldmark.New()`を`goldmark.New(goldmark.WithExtensions(extension.GFM))`に変更した。これにより表、取り消し線、自動リンク、タスクリストが使える。パイプ形式の表、取り消し線、自動リンク、タスクリストを対象とするテーブル駆動のリグレッションテストを`render_test.go`に追加した。サポートするMarkdownの方言がGFMであることを`doc/SPEC.md`に記載した。`extension`パッケージは既存のgoldmarkモジュールに含まれるため、新しい依存は不要だった。
