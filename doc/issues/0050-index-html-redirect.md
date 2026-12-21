---
title: index.htmlという名前のファイルが開けず、/file/・/preview/・/save/が存在しないURLへ301を返す
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ファイル配信ハンドラ（`server.go`）。パス検査担当とGo品質担当の2人のレビュアーが、それぞれ独立に再現した。

### 問題

`http.ServeFile`は、URLのパスが`/index.html`で終わるリクエストを、ディレクトリのURLへ301でリダイレクトする。catscopeにはそのURLをファイルとして扱うハンドラがないため、リダイレクト先は404になる。`server.go`の98、146、151、177行目の`http.ServeFile`が該当し、`index.html`という名前のファイルは、プレビュー、raw表示、ダウンロードのいずれもできない。`/render/`は`ServeFile`を使わないため問題がない。

### 再現と根拠

2人のレビュアーが再現した。

- パス検査担当：`GET /file/sub/index.html -> 301 Location: /file/sub/`、`GET /preview/sub/index.html -> 301 /preview/sub/`、`GET /save/sub/index.html -> 301 /save/sub/`。リダイレクトを辿ると404。
- Go品質担当：`curl -D - /file/docs/index.html`が`HTTP/1.1 301 Moved Permanently`、`Location: ./`を返し、`-L`で辿ると404。レビュー用のテスト`TestReview_IndexHTMLFile`が`GET /file/index.html = 301 (Location "./"), want 200`で失敗する（`/preview`と`/save`も同じ）。

### 影響

誰でも常に起こる（前提条件なし）。生成されたドキュメントやカバレッジレポートなど、きわめて一般的な名前のファイルが、TOP_DIRの下でプレビュー・ダウンロードできない。

### 直し方の案

- 案A：ファイルを自分で開き、`http.ServeContent(w, r, name, info.ModTime(), f)`で配信する。開いた記述子に対して`fstat`できるため、#0049（特殊ファイル）と#0060（シンボリックリンクの競合）の修正も同時に進められる。
- いずれの案でも、`/file/`、`/preview/`、`/save/`の3経路で`index.html`のテストを追加する。

### 関連

- 関連ファイル：`server.go`
- 関連チケット：#0049、#0060
- 所見の記録：paths-5、goquality-3。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
