---
title: 403と404の違いから、TOP_DIR外のパスの存在を確かめられる
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：パスの解決（`pathutil.go`）。パス検査担当とGo品質担当の2人のレビュアーが、それぞれ独立に再現した。

### 問題

`resolvePath`は、`filepath.EvalSymlinks`のエラーを、TOP_DIRに含まれるかの検査（`pathutil.go`の19〜26行目）より先に返す。存在しないパスは404、TOP_DIRの外に存在するパスは403になる。呼び出し側は各ハンドラで同じパターンを使う（`server.go`の81〜89行目ほか、`render.go`の32〜39行目、`upload.go`）。SPEC 4.1とCLAUDE.mdは、TOP_DIRの外のパスは403を返すとしている。既存のテストは、トラバーサルに対して「403または404」を受け付けており（`server_test.go`の68行目、`render_test.go`の378行目）、この差を隠している。

### 再現と根拠

2人のレビュアーが再現した。

- パス検査担当：`/file/..%2foutside/secret.txt`は403、`/file/..%2fnonexistent`は404。
- Go品質担当：`/file/%2e%2e/.../etc/passwd`は403、`.../etc/nonexistent`は404、`.../home/ubuntu`は403、`.../home/nosuchuser`は404。レビュー用のテスト`TestReview_OutsidePathExistenceOracle`が失敗する。

### 影響

- 前提条件：リクエストを送れるクライアント（認証済み、または`--no-password`）。
- 得られるもの：TOP_DIRに閉じ込められたユーザが、サーバ上のどこにファイル、ディレクトリ、ホームディレクトリ（`/home/<user>`）、インストール済みソフト、設定ファイルがあるかを列挙できる。

### 直し方の案

- 案A：`EvalSymlinks`より前に、字句的な検査（クリーンにして結合した`filepath.Join(topDir, urlPath)`がTOP_DIRの内側にあるか）を行い、外へ出るものは`errPathOutsideTopDir`として先に403を返す。TOP_DIR内のシンボリックリンクのための検査は、`EvalSymlinks`の後にも残す。SPEC 4.1の記述はそのまま保てる。
- テストは、「403または404」を許す形をやめて、厳密に403を要求する。

### 関連

- 関連ファイル：`pathutil.go`、`server.go`、`render.go`、`upload.go`
- 関連チケット：#0049（共通ヘルパ）、#0059（`isInsideDir`の修正と同じ箇所）、#0060
- 所見の記録：paths-9、goquality-5。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
