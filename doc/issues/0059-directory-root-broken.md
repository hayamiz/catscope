---
title: --directory /を指定すると、ルート以下のすべてのパスが403になる
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：パスの検査（`pathutil.go`）。

### 問題

`isInsideDir`（`pathutil.go`の32行目から）は接頭辞を`dir + "/"`で作る。TOP_DIRがファイルシステムのルート`/`のとき、接頭辞は`//`になり、どのパスも一致しない。

### 再現と根拠

再現した（パス検査担当）：`catscope --no-password --port 4702 --directory /`で、`/api/lsdir/`は200、`/api/lsdir/etc`は403、`/file/etc/hostname`は403。

### 影響

前提条件はTOP_DIRがルートであること。ルートのトップレベルの一覧は表示されるが、ファイルとサブディレクトリがすべて403になり、使えない。

### 直し方の案

- 案A：`rel, err := filepath.Rel(dir, path)`で、`rel == ".."`または`"../"`で始まるときに拒否する。
- 案B：`dir`がすでにパス区切りで終わっている場合を特別扱いする。
- どちらの案でも、`dir == "/"`の行を表形式のテストに加える。

### 関連

- 関連ファイル：`pathutil.go`、`pathutil_test.go`
- 関連チケット：#0058、#0060
- 所見の記録：paths-7。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
