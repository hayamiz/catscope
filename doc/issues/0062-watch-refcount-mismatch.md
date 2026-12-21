---
title: WebSocketの監視の参照カウントがクライアントごとの状態と一致せず、他クライアントの監視が外れ、監視が漏れる
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ウォッチャー（`watcher.go`）。ウォッチャー担当とGo品質担当の2人のレビュアーが、それぞれ独立に再現した。#0033が扱う、ファイル監視のキーの不一致（`file_modified`などが届かない問題）とは別の問題で、`watch_dir`/`dir_changed`にも影響する。

### 問題

1. 持っていない監視の解除（watcher-1）：`unwatch`/`unwatch_dir`のハンドラ（`watcher.go`の333〜342行目、360〜374行目）は、そのクライアントが監視を保持しているか確認せず、`hub.removeWatch`/`removeDirWatch`（205〜219、230〜244行目）を無条件に呼ぶ。`delete(client.watchedDir, absPath)`は、キーがあったかを返さない。その結果、ハブの参照カウントが他のクライアントの分まで減り、0になるとfsnotifyの監視が外れて、他のクライアントは`watchedDir`にそのパスを持ったまま通知を受けられなくなる。フロントエンドも、この状態を自然に作り出す（再接続後の`unwatch_dir`が`app.js`の890〜891行目と732行目、同じファイルを2つのウィンドウで開いた場合のウィンドウごとの`unwatch`）。
2. カウントの漏れ（watcher-2）：`client.watched`/`client.watchedDir`は集合だが、メッセージのたびにハブのカウントが増える（321〜331行目、344〜358行目）。切断時の`unregisterClient`（252〜276行目）は集合のエントリごとに1回だけ減らすので、余分な参照が残り、カウントが0に戻らず、fsnotifyの監視が外れず、`refCounts`/`pathToRel`のエントリがプロセスの存続中残る。逆に、1回の`unwatch`が集合のエントリを消しても、カウントは正のままで、クライアントはまだ欲しいイベントを受けなくなる（同じファイルを2つのウィンドウで開き、片方を閉じると、もう一方の再読み込みが止まる）。標準のフロントエンドも、同じディレクトリの2つのファイル、同じファイルを2つのウィンドウ（`app.js`の335行目、`WindowManager.create`の152行目に重複の検査なし）、削除して作り直したディレクトリの再展開で、同じキーに2回`watch`/`watch_dir`を送る。
3. 相対パスの上書き（watcher-5）：`dirPathToRel[absPath] = relPath`（226行目）、`pathToRel`（201行目）は、絶対パスごとに1つの文字列しか持たず、`watch_dir`のたびに上書きされる。同じディレクトリを異なる書き方（`sub`、`sub/.`、`./sub`、`a/../sub`、シンボリックリンク）で監視する接続が複数あると、すべてのクライアントが最後に書かれた綴りで`dir_changed`を受け取る。フロントエンドは`DirWatcher.dirs`をそのままのキーで引く（`app.js`の615〜616行目）ので、見つからず、更新しない。

### 再現と根拠

ウォッチャー担当が`review_watcher_test.go`（コピーの上の再現テスト。`go test -race -count=1 -run 'TestRV_' -v .`）で再現し、Go品質担当が別のテストで独立に再現した。

- `TestRV_UnwatchByOtherClient`：Aが`watch_dir sub`して`dir_changed`を受け取る。一度も監視していないBが`unwatch_dir sub`を送ると、ハブは`dirRefCounts=map[] fsWatchList=[]`になる（Aは接続中のまま）。Aは、`sub`に次に作ったファイルの通知を受け取らない。Go品質担当の`TestReview_UnwatchDirByOtherClientStealsWatch`も`dirRefCounts = 0 after a foreign unwatch_dir, want 1`で失敗した。
- `TestRV_DoubleWatchLeak`：`watch_dir sub`を2回送ってから閉じると、`clients=0 dirRefCounts=map[.../sub:1] fsWatchList=[.../sub]`。`TestReview_DuplicateWatchDirLeaksRef`も同様（`clients=0 dirRefCounts=1 watchList=[<dir>]`）。
- `TestRV_TwoFilesSameDirLeak`：50接続がそれぞれ`sub/a.txt`と`sub/b.txt`を監視して全部閉じると、`clients=0 refCounts=map[.../sub:50] fsWatchList=[.../sub]`。`TestRV_Stress`では、200接続をすべて閉じたあとも、8つのディレクトリが、カウント2でfsnotifyの監視リストに残った。
- `TestRV_RelPathOverwrite`：Aが`sub`、Bが`sub/.`を監視すると、Aは`{"type":"dir_changed","path":"sub/."}`を受け取る。Go品質担当の`TestReview_DirAliasGetsWrongPath`では、`client A watched "real" but got dir_changed for "link"`になった。

### 影響

- 前提条件：2つ以上のWebSocket接続（ブラウザのタブ2つで十分）。認証済みのユーザ、または`--no-password`でポートに到達できる者。悪意がなくても起こる。
- 得られるもの：接続した任意のクライアントが、ほかのすべてのクライアントのライブ更新（現在はツリーの更新、#0033の修正後はファイルの再読み込み）を黙って止められる。長時間動かすサーバで、ハブのマップとinotifyの監視が単調に増える（接続を保持せずにinotifyの監視を固定することもできる）。同じディレクトリが2つの名前で表示されると、ツリーが更新されない。

### 直し方の案

- クライアントが実際に保持しているときだけ減らす（`if _, ok := client.watchedDir[absPath]; !ok { continue }`）。クライアントごとの状態を正とし、ハブのカウントはそこから導く。
- クライアントごとの構造をカウンタのマップ（`map[string]int`）にするか、クライアントごとにwatchを冪等にする（集合に新しく入ったときだけハブのカウントを増やし、取り除いたときだけ減らす）。
- 相対パスはクライアントごとに保持し（`client.watchedDir[absPath] = relPath`、または絶対パスごとの名前の集合）、各クライアントに自分の名前を送る。サーバで正規の相対パス（解決した絶対パスをTOP_DIRからの相対にしたもの）を使う案もあり、#0065のパス反映の問題も解消できる。
- #0033の修正ではキーがファイルのパスに変わる。「同じファイルを2つのウィンドウで開く」場合に二重監視になるため、その修正と同時に、いずれかの方式を採用する。

### 関連

- 関連ファイル：`watcher.go`、`frontend/js/app.js`
- 関連チケット：#0033（ファイル監視の修正と同時に直すべき）、#0063、#0064、#0065、#0069
- 所見の記録：watcher-1、watcher-2、watcher-5、goquality-4。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/watcher.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
