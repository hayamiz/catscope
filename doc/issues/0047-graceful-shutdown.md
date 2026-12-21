---
title: シグナルの処理とグレースフルシャットダウンがなく、アップロードの一時ファイルが残る
type: enhancement
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：サーバの起動・終了（`main.go`）、ウォッチャー、アップロード。HTTP担当、ウォッチャー担当、Go品質担当、アップロード担当のレビュアーが、それぞれ別の面から同じ原因を指摘した。

### 問題

1. `main.go`の151〜161行目に、SIGINT/SIGTERMの処理も`Server.Shutdown`もない。`http.ListenAndServe`はエラー時にしか戻らず、その後`os.Exit(1)`が呼ばれるため、`defer watcher.close()`（152行目）は実行されない。
2. シグナルで止まったとき、実行中のリクエストは後処理なしで切られる。アップロードの`upload.go`の414〜420行目のdeferによる一時ファイルの削除も走らず、`.catscope-upload-*`が残る。SPEC 3.6と4.4は「あらゆるエラーで削除する」と述べている。残った一時ファイルは`/api/lsdir/`では意図的に隠される（`server.go`の223行目）ため、誰にも気付かれない。`/file/`では取得できる。
3. `watcher.go`の`close()`自体も、`fsWatcher.Close()`のエラーを無視し、保留中のデバウンスタイマーを止めず、クライアントの接続を閉じない。ハブが閉じられたあとにタイマーが発火すると、ハブが管理しない接続に書き込む。WebSocketのハンドラは`r.Context()`で`conn.Read`するが、ハイジャックした接続ではサーバのシャットダウンで取り消されないため、将来`Server.Shutdown`を入れても、これらのハンドラは終わらない。
4. `server.go`の44〜54行目と`auth.go`の453〜460行目では、テンプレートの読み込み・パースの失敗がログに出るだけで、nilのテンプレートがそのまま使われる（埋め込みのため実際には起こらない）。

### 再現と根拠

- アップロード担当が再現した（SIGTERM）：
  ```
  $ { printf PARTIAL; sleep 20; } | curl -b jar2 -H 'Content-Type: application/octet-stream' -T - -X POST 'http://127.0.0.1:4722/api/upload/priv?name=big.bin' &
  $ kill -TERM <catscope pid>; ls -lA top2/priv
  -rw-r--r-- 1 ubuntu ubuntu  7 .catscope-upload-69856f9b0298a64d
  ```
  一時ファイルが219個残ったディレクトリでも、`/api/lsdir/`はそのどれも表示しなかった。
- SIGINT（Ctrl-C）とディスクが満杯になった場合は、コードの読み取りのみで再現していない。
- ウォッチャーの`close()`とテンプレートの項目は、コードの読み取りのみ。

### 影響

- アップロード中にcatscopeをシグナルで止めると、ディスクに一時ファイルが（1回のアップロードあたり、サイズの上限まで）残り、そのまま気付かれない。
- ほかは現状ではプロセスが終了するので影響は小さい。ハブを閉じてプロセスを続ける場合（テストなど）にリークになる。

### 直し方の案

- 案A：`http.Server`と`signal.NotifyContext`で`Shutdown`を呼び、短い期限を付ける。ハブの`close()`がすべてのクライアント接続を`StatusGoingAway`で閉じ、タイマーを止め、fsnotifyを閉じるようにする。
- 案B：シグナル経路で進行中の一時ファイルを削除する（またはLinuxの`O_TMPFILE`と`linkat`を使い、一時ファイルを名前なしで作る）。
- 案C：起動時、または`lsdir`の際に、残った`.catscope-upload-*`をログに出す（隠すだけにしない）。
- テンプレートは`template.Must`にするか、`setupRoutes`/`newWatcherHub`がエラーを返して`main`が起動時に終了するようにする。

### 関連

- 関連ファイル：`main.go`、`watcher.go`、`upload.go`、`server.go`、`auth.go`
- 関連チケット：#0046（`http.Server`の作成と同じ箇所）、#0068（パニックの整理）
- 所見の記録：http-8、watcher-11、goquality-12（シャットダウンの部分）、upload-4（SIGTERM時の一時ファイル）。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`、`watcher.md`、`goquality.md`、`upload.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
