---
title: POST /loginと/logoutにOrigin検査がなく、別サイトのページからログインを妨害できる
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：認証（`auth.go`）。

### 問題

1. `POST /login`（`auth.go`の480〜518行目）は`sameOrigin`を呼ばず、どのOriginも、どのContent-Typeも受け付ける。`text/plain`でも通るのでCORSのプリフライトが不要になる。失敗はユーザのブラウザのアドレスに数えられ、レート制限のキーも共有される（351〜353行目、`hostcheck.go`の187行目）。待ち時間のあいだは正しいパスワードにも429が返り、5分に1回の誤った試行でそのアドレスを上限に保ち続けられる。SPEC 4.5はSSHフォワーディングでアドレスが共有される場合を述べているが、別サイトのページがユーザ自身のブラウザからこれを起こせる点は書かれていない。
2. `POST /logout`（534〜552行目）にも`sameOrigin`がない。CLAUDE.mdは、副作用のあるエンドポイントでOriginを`sameOrigin`で検査すると定めている。同一サイトの別ポートのページからは、SameSite=Strictでもcookieが送られる。

### 再現と根拠

- ログイン（認証担当、外部のOriginを付けた`curl`で再現。実際の別サイトのページからは実行していない）：`curl -H 'Origin: http://evil.example' -H 'Content-Type: text/plain' -d '{"passwordHash":"x"}' http://127.0.0.1:4711/login`を6回で`401 401 401 401 401 429`。待ったあとの1回は`401`で`retryAfter 2`。続けて、正しいハッシュを通常のリクエストで送ると`429 {"error":"too many failed login attempts","retryAfter":2}`になった。正しいハッシュを`Origin: http://evil.example`と`Content-Type: text/plain`で送ると200で`Set-Cookie`が付いた。
- ログアウト：`curl -X POST -H 'Origin: http://evil.example' -b catscope_session=<token> http://127.0.0.1:4711/logout`が200になり、そのトークンは以後401になった。

### 影響

- ログイン：ユーザのブラウザで任意のサイトのページが開いている間、ユーザがログインできなくなる。既存のセッションは使い続けられる。さらに、そのページがユーザの試行回数を消費できる。同じアドレスの別のクライアント（SSHフォワーディング、リバースプロキシ、NAT）やローカルの別ユーザからも起こせる。
- ログアウト：強制ログアウトのみ。

### 直し方の案

- `!sameOrigin(r)`のとき403を返す（失敗回数には数えない）。`Content-Type: application/json`も必須にすると、クロスサイトのベクトルがなくなる。アドレス共有の場合（SPECの記載どおり）は残る。
- `/logout`にも`if !sameOrigin(r) { 403 }`を入れる。
- 両方にテストを追加し、SPEC 4.5に反映する。

### 関連

- 関連ファイル：`auth.go`、`hostcheck.go`
- 関連チケット：#0034（ログインの試行回数制限）、#0045（ログイン本文の上限）、#0053（cookieのポート共有）
- 所見の記録：auth-2、auth-7。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/auth.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
