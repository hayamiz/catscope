---
title: /assets/が認証なしで生のテンプレートとディレクトリ一覧を返し、埋め込みアセットにキャッシュ用のヘッダがない
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：`/assets/`（`server.go`、`auth.go`）。HTTP担当とGo品質担当が、それぞれ独立に再現した。

### 問題

1. `handleAssets`（`server.go`の258〜270行目）が`frontend`ツリー全体に`http.FileServer`を使う。そのため、認証なしで`GET /assets/`が展開前の`index.html`のテンプレート（`{{.Version}}`、`{{.UploadEnabled}}`が見える）を返し、`/assets/login.html`が200、`/assets/css/`がディレクトリ一覧を返す。SPEC 3.5は`css/`、`js/`、`icons/`しか挙げていない。`auth.go`の`authMiddleware`は`/assets/`を認証の対象外にしている。ハンドラは`r.URL.Path`をその場で書き換えてもいる（267行目）。
2. `embed.FS`のファイルには更新時刻がないため、`/assets/`の応答に`Last-Modified`、`ETag`、`Cache-Control`がなく、`app.js`（94,717バイト）とフォントが、毎回全量ダウンロードされる。

### 再現と根拠

再現済み（HTTP担当とGo品質担当）。

- `curl -si http://127.0.0.1:4752/assets/`は200、3513バイト、本文に`data-upload-enabled="{{.UploadEnabled}}"`を含む。
- `/assets/css/`は`<a href="style.css">`を含むディレクトリ一覧を返す。
- `curl -si /assets/js/app.js`には検証用のヘッダもキャッシュ用のヘッダもない。

### 影響

秘密は露出しない（アセットは公開情報）。ただし、認証前に到達できる範囲が仕様より広い。キャッシュ用のヘッダがないため、読み込みが遅くなる（特に遠隔の接続）。

### 直し方の案

- `css`、`js`、`icons`、フォントのサブツリーだけを`/assets/`で配信し、HTMLのテンプレートとディレクトリには404を返す。`r.URL.Path`を書き換えず、`http.StripPrefix`を使う。
- ビルドから導いた`ETag`（バージョンまたは内容のハッシュ）と`Cache-Control: no-cache`を付ける。

### 関連

- 関連ファイル：`server.go`、`auth.go`、`doc/SPEC.md`の3.5
- 関連チケット：#0043（ヘッダ全般）
- 所見の記録：http-9、goquality-11。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
