---
title: 監視中のディレクトリを削除して作り直すと、全クライアントが切断するまで再び監視されない
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ウォッチャー（`watcher.go`）とツリーの再展開（`frontend/js/app.js`）。

### 問題

inotifyは、ディレクトリのinodeが削除されると監視を落とす（fsnotifyもリストから外す）が、ハブの`dirRefCounts[dir]`は1以上のまま残る。

1. フロントエンドが親を更新する前にディレクトリが戻った場合、フロントエンドはそれを展開済みとして再表示し、何も送らない。サーバには新しいinodeへのinotify監視がない。
2. フロントエンドがディレクトリの消失を見た場合は`unwatch_dir`を送るが、サーバは`resolvePath`が存在しないパスで失敗するため、これを無視し（`watcher.go`の360〜374行目）、カウントが1のまま残る。ユーザが作り直したディレクトリを展開すると`watch_dir`でカウントが2になるが、`ensureFSWatch`（176〜185行目）は`== 1`のときにしか`fsWatcher.Add`を呼ばないので、監視が追加されない。
3. どちらの経路でも、そのディレクトリは`dir_changed`を受けなくなる。`fsWatcher.Add`が1回失敗した場合（EACCES、ENOSPC）も、参照が残っている限り再試行されない。
4. 消えたファイル・ディレクトリの`unwatch`/`unwatch_dir`が飛ばされると、クライアントの集合のエントリとハブのカウントが、接続が閉じるまで残る。
5. フロントエンドは、更新中にディレクトリを再展開したときに`watch_dir`を送らない（`app.js`の860〜878行目、888〜892行目）。

### 再現と根拠

ウォッチャー担当が再現した（`/tmp/.../work-watcher/review_watcher_test.go`の`TestRV_DirRecreate`、`TestRV_DirRecreate2`）。

- `TestRV_DirRecreate`：`rm -r sub`と`unwatch_dir sub`のあと、`dirRefCounts=map[top:1 top/sub:1] fsWatchList=[top]`。
- `TestRV_DirRecreate2`：rm、`unwatch_dir`、mkdir、`watch_dir sub`の順で、`dirRefCounts=map[.../sub:2] fsWatchList=[]`。`sub/new.txt`を作っても、1秒以内に通知が届かない。

### 影響

- 前提条件：展開しているディレクトリが削除され、作り直されること（`rm -rf build && mkdir build`、`git checkout`、出力ディレクトリを作り直すビルドツール）。
- 得られるもの：最もよく変わるディレクトリ（ビルドの出力など）で、ファイルツリーが無言で古いままになる。回復するには、接続中のすべてのクライアントがページを再読み込みするしかない。

### 直し方の案

- fsnotifyの監視が実際に入っているかを追跡する（`Add`成功後に立てて、`Remove`/`Rename`のイベント、`Add`の失敗で下げる`map[string]bool`）。参照が追加されたとき、監視が入っていなければ`Add`を呼ぶ。
- `unwatch*`は、`resolvePath`をもう一度呼ぶ代わりに、クライアント自身の表（監視時に相対パスごとの絶対パスを保存したもの）を使って解決する。そうすれば、消えたパスの参照も解放できる。
- フロントエンドは、更新中にディレクトリを再展開したとき`watch_dir`を送る。

### 関連

- 関連ファイル：`watcher.go`、`frontend/js/app.js`
- 関連チケット：#0062（カウントの不一致と一緒に修正すると良い）、#0033、#0071（折りたたみ後の監視）
- 所見の記録：watcher-3。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/watcher.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
