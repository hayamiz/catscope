---
title: ファイルウィンドウのタイトルバーにraw/pretty-printの切り替えスイッチを追加する
type: feature
priority: medium
status: resolved
created: 2026-04-17
updated: 2026-04-18
---

## Description

各ファイルウィンドウのタイトルバーに、生のデータ表示と、レンダリング／pretty-print表示を切り替えるトグルスイッチを追加する。トグルの挙動はファイルの種類によって異なる。

| ファイルの種類 | rawモード | prettyモード |
|---|---|---|
| Markdown（`.md`） | プレーンテキスト | HTMLにレンダリングしたプレビュー |
| JSON（`.json`、`.jsonl`） | 生のテキスト | pretty-printしたJSON（インデント付き） |
| YAML（`.yaml`、`.yml`） | 生のテキスト | pretty-printしたYAML |
| ソースコード（`.c`、`.go`、`.sql`、`.js`、`.py`など） | プレーンテキスト | シンタックスハイライト付きのコード |

ファイルの種類ごとの既定のモードは未定である（多くはrawになりそうだが、変わる可能性がある）。

### 背景

現在、ファイルのプレビューは生のテキストだけを表示する。pretty-print／レンダリングのトグルを加えれば、生データを見られる状態を保ったまま、構造化されたファイルの可読性が大きく向上する。

## Triage

- Complexity: high
- Mechanical fix: yes
- Requires user decision: no
- Notes: 設計上の決定はすべて解決済みである。現在のコードベースで確認した（2026-04-18）。
  - **バックエンド**：`server.go`には、既存の`/file/`、`/preview/`、`/save/`のハンドラと並べて、新しい`GET /render/{path...}`ルートを追加するための整ったパターンがある。新しい`handleRender`関数は、`handlePreview`が使うパス解決とセキュリティ検証のパターンに従えばよい。Goの依存を3つ追加する必要がある（goldmark、chroma、bluemonday）。`go.mod`には現在fsnotifyとnhooyr.io/websocketしかない。
  - **フロントエンド**：`app.js`では、`PreviewWindow.prototype.init`がタイトルバーを「タイトルのspan、コピーボタンのコンテナ、閉じるボタン」の順に構築している。トグルボタンは、コピーボタンのコンテナと閉じるボタンの間に挿入する。`loadContent()`は内容を描画する唯一の入口であり、トグルの状態によって`/preview/`（raw）か`/render/`（pretty）のどちらから取得するかを分岐させる。`detectTextAndEnableCopy`メソッドはすでにContent-Type検出のためにHEADリクエストを行っており、これをトグルを表示するかどうか（テキストとしてレンダリング可能なファイルの種類だけ）の判断に使える。
  - **作業項目**：(1)goldmark／chroma／bluemondayのパイプラインを持つ新しい`handleRender`ハンドラ、(2)ハンドラでの10MBのファイルサイズ検査（JSONのエラー本文付きで413を返す）、(3)`frontend/icons/`へのトグルボタンのSVGアイコンの追加、(4)タイトルバーのDOMへのトグルボタンの追加、(5)トグルの状態による`loadContent`／`reload`の分岐、(6)レンダリングされたHTML出力用のCSS（Markdownのスタイル、シンタックスハイライトのテーマ）、(7)新しいエンドポイントを記載するSPEC.mdの更新、(8)renderハンドラのユニットテスト、(9)トグルの挙動のPlaywrightテスト。
  - 解決を妨げる問題や曖昧な点は残っていない。見積もりの作業量は約7〜9時間。（2026-04-18時点のトリアージ）

## Implementation Notes

### 設計上の論点

1. **クライアント側かサーバ側のレンダリングか**：レンダリングは、JavaScriptライブラリを使ってブラウザ内で完結させることも、生成したHTMLを返すサーバ側のAPIで行うこともできる。クライアント側は、サーバを単純に保ち、追加の依存を避けられる。サーバ側は、フロントエンドを軽量に保ち、Goのライブラリを活用できる。

2. **スクリプト注入の防止（重要）**：ファイルの内容をHTMLとしてレンダリングする場合（特にMarkdownのプレビュー）、ユーザーが制御できる内容を無害化して、XSS攻撃を防ぐ必要がある。具体的には次のとおり。
   - MarkdownのHTML出力にある`<script>`タグ、イベントハンドラ（`onclick`、`onerror`など）、`javascript:`のURIを除去またはエスケープする。
   - シンタックスハイライトの出力が正しくエスケープされていることを保証する。
   - iframeやサンドボックス化された環境でレンダリングする場合は、厳格なContent Security Policy（CSP）を使う。
   - サーバ側でレンダリングする場合は、クライアントに送る前にHTML出力を無害化する。

3. **ライブラリの選定**：クライアント側でレンダリングする場合の候補は、`marked`（Markdown）、`highlight.js`や`Prism`（シンタックスハイライト）などである。しかし、現在のプロジェクトの原則は「バニラJSのみ、フレームワークなし、ビルドツールなし、CDN依存ゼロ」である。この制約を、レンダリングの要件と両立させる必要がある。

### 推奨する方式：サーバ側のレンダリング

「バニラJS、フレームワークなし、CDNなし」の制約を保つため、サーバ側のレンダリングを推奨する。

**新しいエンドポイント**：`GET /render/{path}?format=pretty&type={filetype}`

**必要なGoの依存**：
- `github.com/yuin/goldmark` — MarkdownからHTMLへの変換
- `github.com/alecthomas/chroma` — シンタックスハイライト
- `github.com/microcosm-cc/bluemonday` — HTMLの無害化（XSSの防止）
- `encoding/json`（標準ライブラリ）— JSONのpretty-print

**フロントエンドの変更**：タイトルバーにトグルボタンを追加し、ウィンドウごとにraw/prettyの状態を保持して、モードに応じて`/render/`または`/preview/`から取得する。

### 代替案：クライアント側のレンダリング

JSライブラリ（marked、highlight.js、DOMPurify）の同梱が必要になり、バニラJS／CDN依存ゼロの制約と衝突する。この制約を緩めない限り推奨しない。

### 決定事項

1. **サーバ側のレンダリング** — 採用
2. **Goの依存** — 追加してよい（goldmark、chroma、bluemonday）
3. **既定のモード** — すべてのファイルの種類でraw
4. **ファイルサイズの上限** — 10MB。超過した場合は、トグルボタンを無効にし、ホバー時のツールチップにサイズの制約を表示する
5. **状態の保持** — ファイルごとの記憶は不要

## Resolution

`render.go`の新しい`GET /render/{path...}`エンドポイントによって、サーバ側のレンダリングを実装した。Goの依存としてgoldmark（Markdown）、chroma（シンタックスハイライト）、bluemonday（XSSの無害化）を追加した。10MBのファイルサイズ上限を超えると413を返す。フロントエンドでは、レンダリング可能なファイルの種類について、タイトルバーに`{ }`のトグルボタンを追加し、`/preview/`（raw）と`/render/`（pretty）のモードを切り替える。既定はrawである。SPEC.mdに、新しいエンドポイント、トグルの説明、依存の表を追記した。
