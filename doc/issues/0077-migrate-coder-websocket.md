---
title: 非推奨のnhooyr.io/websocketを使い続けており、github.com/coder/websocketへの移行が要る
type: chore
priority: low
status: open
created: 2026-12-23
updated: 2026-12-23
---

## Description

### 背景

#0057（依存の更新）の調査で見つかった。#0057の決定事項3で、この移行は別のチケットに切り出した（v2.5.0のリリースを止める理由がなく、新しい依存の取得が要るため）。2026-12-23の#0042・#0057・#0074のレビューで、取り込んだ後にこのチケットを作ると決めた。

### 問題

- `nhooyr.io/websocket`（v1.8.17）は`github.com/coder/websocket`に移り、非推奨になっている（staticcheck SA1019）。今後の修正は移行先にだけ入る見込みである。
- 使っている箇所は次のとおり。いずれも移行先に同名のAPIがある（nhooyrのフォーク）。ただし#0057の時点では、移行先がローカルのモジュールキャッシュになく、コンパイルは確かめていない。
  - `watcher.go`：`websocket.Conn`、`websocket.Accept(w, r, nil)`、`conn.Write(ctx, websocket.MessageText, data)`
  - `watcher_test.go`：`websocket.Dial`、`websocket.DialOptions`、`conn.Close(websocket.StatusNormalClosure, "")`

### 直し方の案

- import pathを`github.com/coder/websocket`に置き換え、`go get github.com/coder/websocket@latest`と`go mod tidy`を実行する。
- 文書を直す：CLAUDE.mdのTech Stack、doc/SPEC.mdの依存の表（844行目付近）、hostcheck.goの182行目付近のコメント。NEWS.mdの過去の版の記載は変えない。
- `websocket.Accept`の既定の`Origin`の検査と、hostcheck.goの`sameOrigin`が、移行後も同じ結果になるかを確かめる（#0032の検査）。
- 確認：`make lint`、`go test ./...`、e2eテスト（WebSocketのライブリロードを含む）、`make vuln`。

### 関連

- 関連ファイル：`watcher.go`、`watcher_test.go`、`go.mod`、`go.sum`、`hostcheck.go`、`CLAUDE.md`、`doc/SPEC.md`
- 関連チケット：#0057（切り出した元）、#0032（WebSocketの`Origin`の検査）
