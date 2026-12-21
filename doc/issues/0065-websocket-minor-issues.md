---
title: WebSocketの細かな問題（ログアウト後の接続、親ディレクトリの監視、タイマーの取消し、監視数の上限）
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ウォッチャー（`watcher.go`）。参照カウント（#0062）、ディレクトリの作り直し（#0063）、ロックの下での送信（#0064）に入らない、影響の小さい4件をまとめる。

### 問題

#### 1. ログアウトしたあとも、開いていたWebSocketが通知を受け続ける（watcher-6）

セッションは接続のハンドシェイクでしか検査されない（`watcher.go`の307〜376行目、`auth.go`の417〜441行目）。`POST /logout`はセッションを消すが、そのセッションで張られたWebSocketを閉じず、再検証もしない。接続は`dir_changed`を受け続け、TOP_DIR配下の任意のディレクトリへの新しい`watch_dir`も登録できる。

#### 2. 空のパスの`watch`が、TOP_DIRの親に監視を付ける（watcher-7）

`resolvePath(topDir, "")`はTOP_DIR自身を返すため、ハンドラは`filepath.Dir(absPath)`、つまりTOP_DIRの親ディレクトリを監視する（`watcher.go`の321〜331行目。`parentDir := filepath.Dir(absPath)`がTOP_DIRに対して検査されない）。

#### 3. 対応する型のないイベントが、保留中のデバウンス通知を取り消す（watcher-8）

保留中のタイマーは、パス上のあらゆるイベントで止められる（`watcher.go`の94行目の`timer.Stop()`）が、新しいタイマーはWrite/Rename/Removeのときにしか始まらない（107行目の`if msgType != ""`）。そのため、Writeの後100ms以内に来た`Chmod`（`msgType`が空）が、保留中の`file_modified`を捨てる。また最後のイベントの型が勝つため、Writeのあとに、Remove+Createが来る場合（リネームによる保存）は`file_deleted`で終わりうる。

#### 4. 監視の数に上限がなく、`Add`の失敗がクライアントに見えない（watcher-9）

接続は、TOP_DIR配下のすべてのディレクトリに監視を登録できる（`watcher.go`の344〜358行目、176〜185行目）。各監視はcatscopeを動かすユーザのinotifyの監視を1つ消費する（`fs.inotify.max_user_watches`は古いカーネルで8192。そのユーザのエディタやビルドツールと共有）。上限に達すると`fsWatcher.Add`がENOSPCで失敗し、サーバは要求のたびにErrorレベルでログを書き（クライアントがログを溢れさせられる）、要求元とその後のクライアントは無言で更新を受け取れない（再試行もされない、#0063）。`newWatcherHub`は、`max_user_instances`が尽きたとき、エラーを`main`に返さずにパニックする（`watcher.go`の42〜46行目）。

### 再現と根拠

- 1（再現済み）：`TestRV_LogoutKeepsWS`。`auth.deleteSession(token)`のあとも、開いたままの接続が、ルートの`dir_changed`を受け取り、さらに`watch_dir newdir`を送ると`dir_changed newdir`を受け取った。
- 2（再現済み）：`TestRV_WatchRootParent`。TOP_DIRが`/tmp/.../001/top`のとき、`{"type":"watch","path":""}`のあと`refCounts=map[/tmp/.../001:1] fsWatchList=[/tmp/.../001]`。現状では、メッセージは発生しない（親ディレクトリのイベントはどのキーとも一致しない）。
- 3（コードからの判断。`timer.Stop()`が`switch`より前に走り、`msgType != ""`が再設定を飛ばす）。現在は#0033のため観測できない。
- 4（コードのみ。実際にホストのinotifyの予算を消費してしまうため実行していない。ここでの上限は501427）。
- 再現テストは`/tmp/claude-326/s/306250394864/scratchpad/fullreview/work-watcher/review_watcher_test.go`（ウォッチャー担当）にある。

### 影響

- 1：ユーザがログアウトしたあと（セッションの漏れを疑った場合など）も、古い接続を持つ者が、どのディレクトリがいつ変わったかを知り続けられる（ファイル名や内容は分からない）。
- 2：現状ではinotifyの無用な監視が増える以外に影響はない。#0033の修正でキーがファイルのパスになり、親ディレクトリのイベントが名前で照合されるようになると、TOP_DIRの兄弟の名前や変更が漏れうる。明示的な検査が必要になる。
- 3：#0033のあと、ファイル通知が働くようになってから、再読み込みが失われる（`cp -p`、`rsync`、書いたあとに`touch`、モードを戻すエディタ）。
- 4：1つのクライアントが、そのユーザのinotifyの予算を使い果たせる。catscopeのすべてのユーザと、同じUnixユーザの他のツールのライブ更新が壊れる。

### 直し方の案

- 1：セッショントークンを`wsClient`に記録し、`handleLogout`で閉じる（ハブのメソッド`closeSession(token)`）。または送信のたびに再検証する。
- 2：`absPath == topDir`のとき、または対象がディレクトリのとき`watch`を拒否し、追加の前に`isInsideDir(parentDir, topDir)`を保証する。
- 3：イベントがメッセージに対応するときにだけタイマーを止めて再設定する。最終的なメッセージは、発火時のファイルの状態（存在すれば`file_modified`、なければ`file_deleted`）で決める。#0033の修正メモの、Createについての案と整合する。
- 4：接続ごとの監視の数に上限を付ける（UIが必要とするのは多くて数百）。超過した要求は無視するか接続を閉じる。`Add`の失敗をレート制限付きのWarnで記録する。`newWatcherHub`はエラーを返す。

### 関連

- 関連ファイル：`watcher.go`、`auth.go`
- 関連チケット：#0033（3と2は、この修正のときに必ず確認する）、#0053（セッションの管理）、#0062、#0063、#0064、#0069
- 所見の記録：watcher-6、watcher-7、watcher-8、watcher-9。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/watcher.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
