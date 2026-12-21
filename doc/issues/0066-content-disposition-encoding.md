---
title: /save/のContent-Dispositionがファイル名を文字列整形で組み立て、引用符や非ASCII文字がエンコードされない
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：`/save/`（`server.go`）。パス検査担当、XSS担当、Go品質担当の3人のレビュアーが、それぞれ独立に再現した。

### 問題

`server.go`の176行目が`fmt.Sprintf("attachment; filename=\"%s\"", filename)`でヘッダを作る。ファイル名の`"`や`\`が引用符の文字列を途中で閉じ、後続を別のパラメータとして解釈させられる（例：`x.txt"; filename="x.sh`や`filename*=`の上書き）。非ASCII文字は、RFC 5987の`filename*`ではなく、生のUTF-8バイトとして送られる。CR/LFはnet/httpが空白に置き換えるため、レスポンス分割は起こらない。

### 再現と根拠

3人が再現した（ヘッダのみ。ブラウザの保存動作は未確認）。

- `q"; filename="evil.html`という名前のファイル：`Content-Disposition: attachment; filename="q"; filename="evil.html"`。
- `日本語.txt`：`filename="..."`の中が生のUTF-8バイト。
- `curl -I /save/%22%3E%3Cimg…%3E.eps`：`Content-Disposition: attachment; filename=""><img src=x onerror=(…).push("name-eps")>.eps"`。
- Go品質担当のテスト`TestReview_SaveQuotedFilename`：`Content-Disposition: attachment; filename="a"; filename="evil.sh"`。

### 影響

- 前提条件：名前に`"`、`\`、`;`、非ASCII文字を含むファイル。
- 得られるもの：ファイル名自体で、保存名（例：拡張子）が変えられる。日本語の名前は、ブラウザの推測に依存する（一部のブラウザで文字化けする）。

### 直し方の案

- `mime.FormatMediaType("attachment", map[string]string{"filename": filename})`を使う。引用符をエスケープし、非ASCII名には`filename*=utf-8''...`を出力する。
- 引用符と日本語の名前のテストを足す。

### 関連

- 関連ファイル：`server.go`
- 関連チケット：#0044（URLのエンコード）、#0042
- 所見の記録：paths-8、xss-7、goquality-9。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`、`xss.md`、`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
