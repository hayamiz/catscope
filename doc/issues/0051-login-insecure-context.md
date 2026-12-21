---
title: ホスト名や非ループバックIPにHTTPで接続するとログインできず、エラーも表示されない
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ログインページ（`frontend/login.html`）とクリップボード操作（`frontend/js/app.js`）。認証担当とフロントエンド担当の2人のレビュアーが、それぞれ独立にChromiumで再現した。

### 問題

1. `frontend/login.html`の90行目が`crypto.subtle.digest("SHA-256", ...)`でパスワードをハッシュする。`crypto.subtle`はセキュアコンテキスト（HTTPS、または`localhost`・`127.0.0.1`）にしかない。`http://<ホスト名>:4567`や`http://<非ループバックのIP>:4567`では`undefined`になり、送信ハンドラが`TypeError: Cannot read properties of undefined (reading 'digest')`を同期的に投げる。リクエストは送られず、画面には何も表示されない。
2. Promiseの連鎖に`.catch`がない（84〜111行目、103行目付近）。そのため`fetch`のネットワークエラーも、何も表示されないままになる。
3. 同じ原因で、コピーボタン（`app.js`の531〜537行目）も、`navigator.clipboard`がセキュアコンテキストにしかないため、HTTPの非ローカルホストでは`navigator.clipboard.writeText`が例外を投げて、何も起こらず何も表示されない。`writeText`の拒否にも`.catch`がない。

### 再現と根拠

- 認証担当（Chromium + Playwright、`--host-resolver-rules=MAP devbox 127.0.0.1`、`--allowed-host devbox`で起動）：`http://127.0.0.1:4714`では`{"secure":true,"subtle":"object"}`で、ログインすると`/`にリダイレクトされる。`http://devbox:4714`では`{"secure":false,"subtle":"undefined"}`で、URLは`/login`のまま、エラー表示の要素は空、ページエラーは`Cannot read properties of undefined (reading 'digest')`だった。
- フロントエンド担当（同様のマッピングで`catscope.test:4774`）：`{"isSecureContext":false,"subtle":"undefined","clipboard":"undefined"}`。正しいパスワードを入力してLoginを押すと`{"url":".../login","loginPosts":0,"errorShown":"","pageerrors":["Cannot read properties of undefined (reading 'digest')"]}`。`http://127.0.0.1:4774`では同じログインが成功した。
- クリップボードは、`navigator.clipboard`が`undefined`であることは確認した。クリック自体は、レビューが途中で打ち切られたため実行していない。
- 既存のe2eテストには、実際のログインページを通るものがない（`login.spec.ts`は`POST /login`を偽装し、`upload.spec.ts`はAPIでログインする）。

### 影響

- 前提条件：パスワード認証（既定）で、ページをセキュアコンテキストでないオリジンで開くこと。SPEC 4.3が対応済みとして挙げる`--bind 0.0.0.0`と`http://devbox:4567`のような使い方がこれに当たる。
- 得られるもの（失うもの）：リモートからは、SSHポートフォワーディングかTLSのプロキシを使わない限りログインできない。ページには手掛かりがなく、利用者は`--no-password`（認証なし）に向かいやすい。コピー機能も同じ条件で無言で働かない。

### 直し方の案

- 案A：`crypto.subtle`がないときのために、小さな純JSのSHA-256を同梱する（ここでのハッシュは転送用の符号化にすぎない）。
- 案B：サーバ側でハッシュする方式に変える（パスワードそのものを送る）。HTTP上ではハッシュも実質パスワードと同じで（#0054）、案Aと比べると同梱コードが不要になる反面、HTTPでの平文送信になる。
- 案C：最低限、`crypto.subtle`がないことを検知して、localhostまたはHTTPSが必要だと説明するエラーを表示する。
- どの案でも、`.catch`でネットワークエラーを表示し、ホスト名をマッピングして実際のログインページを通るe2eテストを追加する。コピーは非表示のtextareaと`document.execCommand("copy")`による代替、失敗時のトーストを検討する。

### 関連

- 関連ファイル：`frontend/login.html`、`frontend/js/app.js`
- 関連チケット：#0054（ハッシュが実質パスワードであること）、#0069（e2eテストの不足）、#0032（`--allowed-host`）
- 所見の記録：auth-3、frontbuild-1、frontbuild-9。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/auth.md`と`frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
