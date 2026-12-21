---
title: 無視されているエラーと重複した処理、起動時のパニックを整理する
type: refactor
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：Goコード全体（`server.go`、`render.go`、`auth.go`、`watcher.go`、`updater.go`、`main.go`）。`go vet`とgofmtは問題なし、`go test -race -count=3 ./...`も通った（カバレッジは70.8%）。コードからの判断が中心で、再現は伴わない。

### 問題

#### 1. エラーの無視（CLAUDE.md「Do not ignore errors」に反する）

コメントなしに無視されている箇所：

- `server.go`の129、140、254行目（`json.Encode`、`w.Write`）
- `render.go`の84行目
- `auth.go`の`authMiddleware`、`handleLoginSubmit`、`handleLogout`にある`json.NewEncoder(w).Encode`の5か所
- `watcher.go`の64行目（`fsWatcher.Close`）と192行目（`fsWatcher.Remove`）
- `updater.go`の59、64、104〜105行目
- `render.go`の160〜176行目（`Fprint`の結果が捨てられ、関数は常にnilを返す）

`updater.go`の24〜26行目は、`checkWritable`の実際のエラーを「permission denied」に置き換え（`%w`なし）、ENOSPCや読み取り専用のファイルシステムでは誤った説明になる。

#### 2. 重複した処理

- 「`resolvePath` → 403/404 → `os.Stat` → `IsDir` → 404」のブロックが、`handleFile`、`handlePreview`、`handleSave`、`handleRender`にコピーされている（`handleLsdir`と`resolveUploadDir`には変形版がある）。
- JSONのエラー本文が、`server.go`の127〜132行目、`render.go`の48〜54行目、`auth.go`の5か所で手書きされている。`writeJSON`（`upload.go`の147行目）が既にある。
- 起動時のエラーの出し方が不揃い。ディレクトリの検査（`main.go`の83〜107行目）は`slog.Error`、ほかは`fmt.Fprintf(os.Stderr, "Error: ...")`。SPEC 2.3は、サーバが「エラーを表示する」としている。

#### 3. テンプレートのパース失敗が起動時に止まらない

`server.go`の45〜52行目と`auth.go`のログインページのハンドラでは、パースの失敗がログに出るだけで、nilの`tmpl`がそのまま使われ、リクエストのたびに`tmpl.Execute`がパニックする（埋め込みのため現実には起こらない）。`tmpl.Execute(w, nil)`の結果も無視されている。`watcher.go`の42〜46行目の`newWatcherHub`と`server.go`の261行目もパニックする。CLAUDE.mdは「Prefer returning errors over panicking」としている。

#### 4. `lsdir`のパスの表記が正規でない（paths-10）

`handleLsdir`の`relPath`はリクエストの生のパスから作られる（`server.go`の189〜190行目、225〜235行目）。そのため、`/api/lsdir/sub%2f..%2f..%2ftop%2fsub`は`"path":"../top/sub/b.txt"`を返し、同じファイルを通常に一覧したときとは、パスも、そのMD5であるIDも異なる。`/file/a.txt/`（通常ファイルに末尾スラッシュ）は200を返す。TOP_DIRの外へ向くシンボリックリンクは、対象の型で一覧に出るが、アクセスはすべて403になる。隠しファイルにフィルタはない。

### 再現と根拠

- 1〜3はコードの読み取り（Go品質担当、confidence: likely）。
- 4は再現済み（パス検査担当）。2回の`lsdir`の出力と、`/file/a.txt/`が200になることを確認した。

### 影響

保守性の問題で、緊急性は低い。4は、同じファイルに不整合なIDとパスが付くことと、ユーザが開けないエントリが一覧に出ることである。

### 直し方の案

- 共通のヘルパ`resolveRegularFile(w, r, topDir)`を作る（#0049、#0050、#0058の修正もここに入る）。JSONの応答は`writeJSON`に統一する。
- 無視しているエラーは、処理するか、無視して安全な理由をコメントに書く。
- `template.Must`にするか、コンストラクタがエラーを返して`main`が起動時に終了する形にする。`slog`と標準エラー出力の使い分けを決める。
- `relPath`は`filepath.Rel(topDir, filepath.Join(resolved, name))`で作る。TOP_DIRの外へ向くエントリは省くか、印を付ける。ファイルへの末尾スラッシュは拒否する。

### 関連

- 関連ファイル：`server.go`、`render.go`、`auth.go`、`watcher.go`、`updater.go`、`main.go`、`upload.go`
- 関連チケット：#0049、#0050、#0058、#0047
- 所見の記録：goquality-13、goquality-14、paths-10（正規でない`lsdir`のパスの部分）。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/goquality.md`と`paths.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
