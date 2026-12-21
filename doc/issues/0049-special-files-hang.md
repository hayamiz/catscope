---
title: TOP_DIR内のFIFOなどの特殊ファイルがハンドラを止め、スレッドが漏れてサーバが落ちる
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ファイル配信ハンドラ（`server.go`、`render.go`、`mimetype.go`）。パス検査担当とGo品質担当の2人のレビュアーが、それぞれ独立に再現した。

### 問題

1. `handleFile`（`server.go`の91〜98行目）、`handlePreview`（115〜151行目）、`handleSave`（168〜177行目）、`handleRender`（`render.go`の41〜61行目）は、`os.Stat`の後に`info.IsDir()`しか確認せず、`info.Mode().IsRegular()`を確認しない。`mimetype.go`の`isLikelyText`（74〜79行目の`os.Open`）も同じ。
2. 書き手のいないFIFOを`open(2)`すると、書き手が現れるまでブロックする。ブロックした`open`は、リクエストが終わらず、ゴルーチンとOSスレッドが解放されない。クライアントが切断しても解放されない。
3. `lsdir`はFIFOを通常の`file`として一覧に出すため、UIで1回クリックするだけでハンドラが止まる。デバイスファイルも同様に、終わりのないデータを返しうる。
4. `lsdir`の一覧は、シンボリックリンクの指す先がTOP_DIRの外であっても対象の型で一覧に出す（アクセスはどれも403になる）。この部分は#0068で扱う。

### 再現と根拠

- パス検査担当（再現済み）：`mkfifo top/fifo.txt`のあと、`/file/fifo.txt`、`/render/fifo.txt`、`/save/fifo.txt`が`curl -m 3`でタイムアウトした。`ls /proc/<pid>/task | wc -l`は、最初の約33件のハングで39、さらに300件で339になった（リクエスト1件につきスレッド1本、解放されない）。
- Go品質担当（再現済み）：`mkfifo td/pipe.txt`のあと、`/file/pipe.txt`、`/render/pipe.txt`、`/preview/pipe.bin`、`/save/pipe.txt`がすべてタイムアウトした。スレッド数は11から、300リクエスト後に315になった。10,500リクエスト後にはサーバのログに`runtime: program exceeds 10000-thread limit`、`fatal error: thread exhaustion`が出て、プロセスが死んだ。

### 影響

- 前提条件：TOP_DIR内にFIFO（またはブロックする特殊ファイル）があり、リクエストを送れるクライアントがあること（認証済み、または`--no-password`）。ディレクトリを閲覧できるユーザなら、FIFOを置いた人でなくても発動できる。
- 得られるもの：リクエストのたびにスレッドが漏れ、Goのスレッド上限（10,000）でサーバ全体が異常終了する。1回のクリックでもプレビューがハングする。

### 直し方の案

- 案A：4つのハンドラが共有するヘルパ（`resolveRegularFile(w, r, topDir)`のようなもの）で、`info.Mode().IsRegular()`でなければ404（または403）を返す。#0050と#0058の修正も同じヘルパに入れられる。
- 案B：`O_NONBLOCK`で開き、開いたfdを`fstat`して、stat後の差し替え（競合）も閉じる。
- `lsdir`では、通常ファイルでないエントリを別の型で報告するか、一覧に出さない。`syscall.Mkfifo`を使うテストを追加する。

### 関連

- 関連ファイル：`server.go`、`render.go`、`mimetype.go`
- 関連チケット：#0050（`index.html`のリダイレクト。同じヘルパで直せる）、#0058（存在確認の差）、#0060（シンボリックリンクの競合）、#0068（`lsdir`のパスの正規化）
- 所見の記録：paths-4、goquality-1、paths-10（特殊エントリの部分）。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
