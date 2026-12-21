---
title: 全応答にセキュリティ関連のヘッダがなく、他ポートのページからのファイル読み取りやフレーム化を防げない
type: enhancement
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：HTTP応答ヘッダ全般。ファイル中のスクリプト実行に関わる部分は#0042で扱い、このチケットは全応答に共通するヘッダ方針を扱う。

### 問題

1. `Content-Security-Policy`、`X-Frame-Options`（`frame-ancestors`）、`Referrer-Policy`、`Cache-Control`のいずれも、どの応答にも付いていない。`X-Content-Type-Options: nosniff`は`/render/`（`render.go`の83行目）とGoが生成するエラーページにしかない。
2. インデックスページ（`server.go`の66〜75行目）とログインページ（`auth.go`の475行目付近）はフレームに入れられる。`--no-password`では、フレーム化するページがあればクリックジャッキングが成立する。パスワード認証でも、別ポートの同一サイトのページがフレーム化できる。
3. 認証済みのファイル応答には`Last-Modified`はあるが`Cache-Control`がなく、ログアウト後もブラウザにキャッシュが残りうる。
4. `/file/`と`/preview/`は`nosniff`も`Cross-Origin-Resource-Policy`もなく、`Sec-Fetch-Site`の検査もない（xss-5）。テキストを`text/plain`で返すが`nosniff`がないため、別オリジンのページが`<script src="http://127.0.0.1:<catscopeのポート>/file/...">`で読み込むと、Chromiumが古典スクリプトとして実行する。トップレベルの代入がグローバル変数になり、読み込んだページから参照できる。`KEY="value"`形式の設定ファイル、`.js`、JSONP風のデータが対象になる。Hostヘッダ検査（#0032）はこの経路を防がない。

### 再現と根拠

- `curl -si http://127.0.0.1:4752/file/x.html`のヘッダは`Accept-Ranges, Content-Length, Content-Type: text/html; charset=utf-8, Last-Modified, Date`のみ。`curl -si /`と`/login`は`Content-Type`と`Date`のみ（再現済み）。
- 上記4はブラウザで再現した（Chromium）。`DB_PASSWORD="hunter2"`を含む`settings.conf`に対し、:4749のページから`<script src="http://127.0.0.1:474x/file/settings.conf">`を実行した。
  - `--no-password`で`http://localhost:4749`（別サイト）から：`stolen:hunter2`
  - パスワード認証でログイン済みのブラウザの`http://127.0.0.1:4749`から：`stolen:hunter2`
  - 同じ条件の`http://localhost:4749`から：`stolen:none`（SameSite=Strictが別サイトで効いている）
- 1〜3はヘッダの欠落を`curl`で確認した。フレーム化の成否そのものはブラウザで試していない（コードとヘッダからの判断）。

### 影響

- 他ポートの別サーバ（共有サーバの他ユーザ、ローカルの開発用サーバなど）のページを開いたユーザの、TOP_DIR配下のスクリプトとして解釈できるファイルが読まれる。`--no-password`なら、どのWebサイトのページからでも成立する。
- `--no-password`でのクリックジャッキング。キャッシュ経由で、ログアウト後も認証済みの内容が残ること。

### 直し方の案

- 案A：`newHandler`に小さなミドルウェアを置き、全応答に`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`（または`frame-ancestors 'self'`。アプリが自身のページしかフレームに入れない）、`Referrer-Policy: no-referrer`、`Cache-Control: no-store`（または`private, no-cache`）を付ける。`/assets/`は除く。
- 案B：`Cross-Origin-Resource-Policy: same-origin`を全応答に付ける。あるいは/file/、/preview/、/render/、/save/、/api/で`Sec-Fetch-Site`が`same-origin`か`none`でない要求を拒否する。両方を併用することもできる。
- `/file/`、`/preview/`、`/render/`の`Content-Security-Policy`は#0042の案に従う。フロントエンドがこれらのiframeにフォントとドラッグ用のリスナを注入するため、`sandbox`が何を壊すかを確認する。
- 応答ヘッダの検査をGoのテストに加える（#0069）。

### 関連

- 関連ファイル：`server.go`、`auth.go`、`render.go`、`hostcheck.go`
- 関連チケット：#0042、#0032（Hostヘッダ検査。この経路は防がない）、#0053（cookieのポート共有）
- 所見の記録：http-4、xss-5。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`と`xss.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
