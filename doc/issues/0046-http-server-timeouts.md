---
title: HTTPサーバにタイムアウトがなく、遅い接続でファイルディスクリプタを使い尽くされる
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：サーバの起動（`main.go`）。HTTP担当、認証担当、Go品質担当、アップロード担当のレビュアーが、それぞれ別の面から同じ原因を指摘した。

### 問題

1. `main.go`の158行目が`http.ListenAndServe(addr, handler)`を呼ぶため、`ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`、`MaxHeaderBytes`がすべて未設定の`http.Server`が使われる。接続数の上限もない。
2. リクエストヘッダを最後まで送らない接続は、ゴルーチンと接続を無期限に保持する（slowloris）。プロセスのオープンファイル数の上限に達すると`Accept`が失敗し、所有者を含む誰も接続できなくなる。
3. アップロード（`upload.go`）の本文が途中で止まったとき、読み取りの期限がないため接続が開いたまま残る。上限は1接続ずつの上限（`--max-upload-size`）のみで、同時アップロード数の上限もない。

### 再現と根拠

- HTTP担当（再現済み）：最後のCRLFなしで`GET / HTTP/1.1\r\nHost: ...\r\nX-A: b\r\n`を送る2000接続を4751のサーバに張ると、サーバのfd数が11から2011になり、150秒後も2010のままだった。`ulimit -Hn 128`で起動した4753のサーバに300接続を張ると、60秒後も全部開いたままで、`curl http://127.0.0.1:4753/login`は5秒でタイムアウトし（0バイト）、サーバログに`http: Accept error: accept tcp 127.0.0.1:4753: accept4: too many open files; retrying in 1s`が繰り返された。
- 認証担当（20秒のみ確認）：ヘッダの一部だけを送って20秒放置した接続が、ヘッダを完成させた後も処理された。
- アップロード担当：25秒間止めた本文が、クライアントが終えるまで開いたまま維持された。

### 影響

- 前提条件：サーバのポートに接続できること。認証は不要（リクエストが完結しないため）。`--bind 0.0.0.0`では特に深刻。
- 得られるもの：サービス拒否（fdの枯渇により正当なユーザが接続できなくなる）。

### 直し方の案

- 案A：明示的な`http.Server{ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 64 << 10}`を作る。大きなダウンロード、アップロード、WebSocketが長く続くため、全体の`ReadTimeout`/`WriteTimeout`は設定しない。
- 案B：ハンドラごとの期限が必要な場合は`http.ResponseController`（`SetReadDeadline`など）を使う。アップロードの本文にアイドル期限を付ける。
- 案C：`netutil.LimitListener`で同時接続数を制限する。
- `http.Server`を作る変更は#0047（グレースフルシャットダウン）と同じ箇所を触るため、一緒に進めるのが自然。

### 関連

- 関連ファイル：`main.go`、`upload.go`
- 関連チケット：#0045（ログインの本文）、#0047（グレースフルシャットダウン）、#0048（`/render`の資源制限）
- 所見の記録：http-2、auth-9、goquality-12（タイムアウトの部分）、upload-4（止まった本文の部分）。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`、`auth.md`、`goquality.md`、`upload.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
