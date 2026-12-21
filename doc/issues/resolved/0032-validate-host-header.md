---
title: すべてのエンドポイントでHostヘッダを検査してDNSリバインディングを防ぐ
type: bug
priority: high
status: resolved
created: 2026-12-21
updated: 2026-12-21
---

## Description

catscopeは、どのエンドポイントでも`Host`ヘッダを検査していない。そのため`--no-password`で起動していると、DNSリバインディングによって、閲覧者のブラウザを通して他のサイトのページからファイルを読まれうる。`Host`を許可した名前に限って、これを防ぐ。

### 見つけた経緯

#0031（ドラッグ＆ドロップによるアップロード）の設計の検討で、Goのコード（テストを除く）に`Host`と`Origin`のヘッダを読む処理が無いことが分かった。#0031の決定4で、`Host`の検査はすべてのエンドポイントの課題として別のチケットにすると決めた。

### 攻撃の流れ

1. 利用者が`catscope --no-password`を起動する。待ち受けは既定の`127.0.0.1:4567`。
2. 同じマシンのブラウザで、攻撃者のページ`http://evil.example:4567/`を開く。最初は攻撃者のサーバに解決される。
3. 攻撃者はDNSの応答を短いTTLで`127.0.0.1`に切り替える。ページのスクリプトが`/api/lsdir/`や`/file/...`を同じオリジン（`evil.example:4567`）として読むと、要求はcatscopeに届く。
4. catscopeは`Host: evil.example:4567`の要求をそのまま処理する。ブラウザから見ると同じオリジンなので、スクリプトは応答を読める。ディレクトリの一覧もファイルの中身も攻撃者に渡る。

### 影響の範囲

- **`--no-password`のとき**：すべての読み取りのエンドポイント（`/`、`/file/`、`/preview/`、`/render/`、`/save/`、`/api/lsdir/`）と`/ws`が対象になる。
- **パスワード認証が有効なとき**：セッションのCookieは`127.0.0.1`（または`localhost`）に発行されているので、`evil.example`への要求には付かない。認証で401になり、DNSリバインディングでは読まれない。ただし、トリアージで次のことが分かった。`/login`は認証の対象外で、`POST /login`には試行の回数の制限が無い。そのため、DNSリバインディングしたページは、閲覧者のブラウザを通してパスワードを総当たりできる。当たれば、セッションのCookieが攻撃者のドメインに発行されてすべてを読める。パスワードが十分に強ければ現実的ではないが、このモードも対象に含める（決定事項1）。
- **WebSocketのOriginの検査が切ってある**：`watcher.go`の280行目で`websocket.Accept`に`InsecureSkipVerify: true`を渡しており、`Origin`を確かめていない。WebSocketにはブラウザの同一オリジンの制限が掛からない。そのため`--no-password`のときは、DNSリバインディングがなくても、どのサイトのページからでも`ws://127.0.0.1:4567/ws`に接続できる。接続したページは、任意のパスの監視を登録して変更の通知を受け取れる（ファイルの中身は渡らない）。この設定は最初の実装（dcfd72f）からあり、理由は記録されていない。

`--no-password`は利用者が明示的に選ぶモードで、起動時に警告も出る。そのため、`critical`でなく`high`とした。

### 要件

- すべてのエンドポイント（`/login`、`/assets/`、`/ws`を含む）で、`Host`ヘッダのホスト名を次の許可した名前に限る。それ以外は403を返す。
  - IPアドレス（`127.0.0.1`、`[::1]`、`192.168.1.10`など）。DNSリバインディングでは`Host`が攻撃者のドメイン名になるので、IPアドレスは安全に許可できる。
  - `localhost`と、`.localhost`で終わる名前。ブラウザはこれらをDNSに問い合わせずループバックに解決するので、攻撃者は操れない。
  - 新設の`--allowed-host`で指定した名前（リバースプロキシや、ポート転送のサービスのドメインで使う場合）。
- WebSocketでは`InsecureSkipVerify`をやめ、`Origin`を検査する。
- `doc/SPEC.md`に、許可するホストと`--allowed-host`を書く。

### 関係するファイル

- `main.go`：フラグの定義（29〜41行目）と、ハンドラの組み立て。
- `server.go`：`setupRoutes`（18〜34行目）。
- `auth.go`：`authMiddleware`（100行目）。`Host`の検査は、これより外側（先）に置く。
- `watcher.go`：`handleWebSocket`の`websocket.Accept`（280行目）。
- `doc/SPEC.md`

## Triage

- Complexity: medium
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 7-9 (new hostcheck.go and hostcheck_test.go; main.go, watcher.go, server_test.go or watcher_test.go, doc/SPEC.md, README.md; CLAUDE.md if a new file is added)
- Fix strategy: worktree
- Notes: `Host`を検査するミドルウェア、`--allowed-host`（繰り返しを受ける`flag.Value`型）、WebSocketの`Origin`の検査、SPECとREADMEの更新が複数のファイルにまたがる。決めるべき点は2026-12-21の聞き取りですべて決め（決定事項1〜6）、実装の計画と合わせて実装の方針は定まった。

## Implementation Notes

### 決定事項（2026-12-21の聞き取り）

1. **検査の範囲**（決めるべき点1の案A）：パスワード認証の有無にかかわらず、すべてのモードで`Host`を検査する。パスワード認証が有効でも、DNSリバインディングしたページが`POST /login`（試行の回数の制限が無い）でパスワードを総当たりできるため（トリアージで判明）。
   - `os.Hostname()`の名前を既定で許可する（取得に失敗したら加えずに続ける）。`http://devbox:4567`のようにマシン名で使っている人は、そのまま使える。
   - 許可するのは`os.Hostname()`が返す名前との完全な一致だけとする。FQDN（`devbox.lab.example.jp`）で使うなら`--allowed-host`が要る。`devbox.`で始まる名前を広く許すと、攻撃者が`devbox.evil.example`のような名前を使えるので、前方一致にはしない。
   - `--bind`にIPアドレスでなく名前が渡されたら（`net.Listen`は名前も解決するので`--bind devbox`で起動できる）、その名前も許可する。利用者が自分で選んだ名前なので、攻撃者は操れない。
   - 403の本文に、許可されなかった`Host`と「`--allowed-host <name>`で許可できる」という案内を書く。
2. **`--allowed-host`の書き方**（決めるべき点2）：カンマ区切り（`--allowed-host devbox.lab.example.jp,files.example.com`）とフラグの繰り返しの両方を受け付ける。名前は完全な一致だけで、大文字と小文字は区別しない。ワイルドカードは認めない。`*`、`?`、`[`、`\`、`:`、`/`、空白を含む値や空の値は、起動時にエラーを出して終了コード1で終える（`OriginPatterns`に渡したときに`filepath.Match`のメタ文字として解釈されることも防げる）。名前が毎回変わるポート転送のサービスでは、そのつど指定する。
3. **比べ方**（決めるべき点3）：勧めのとおり。`r.Host`からポートを外し、末尾の`.`を1つ取り、小文字にしてから比べる。`Host`が空の要求（HTTP/1.0だけ）は通す。手順は「実装の計画」の「判定の手順」のとおり。
4. **`Host`を書き換えるリバースプロキシ**（決めるべき点4）：支えない。WebSocketの`Origin`は`Host`との一致だけで判定し、`OriginPatterns`は空のままにする。#0031のアップロードの`Origin`の検査も同じ規則にする。
   - 今は`InsecureSkipVerify`のおかげで、`Host`を書き換えるプロキシ（nginxの既定の`proxy_pass`）の後ろでもWebSocketが動いている。この変更でWebSocketの接続が403になり、ツリーの自動の更新が止まる。そのため、`doc/SPEC.md`と`README.md`に「プロキシでは`Host`を引き継ぐ（nginxなら`proxy_set_header Host $host;`）。その名前を`--allowed-host`に渡す」と書く。
   - `Origin`の不一致のログ（`watcher.go`の284行目の`slog.Error`）は`slog.Warn`に下げ、`Origin`と`Host`の値と、プロキシで`Host`を引き継ぐ必要があることを書く。
5. **ログインの試行回数の制限**：#0032には含めず、別のチケット（#0034）にする。#0032は`Host`の検査とWebSocketの`Origin`の検査に絞る。`Host`の検査でDNSリバインディングによる総当たりは防げるが、`--bind 0.0.0.0`で待ち受けているときに同じネットワークから`POST /login`を直接試す総当たりは残るので、その対策を別のチケットで設計する。
6. **実装の順序**：#0032を#0031より先に実装する。#0032で`Origin`を`Host`と比べる共通の関数（例：`sameOrigin(r *http.Request) bool`）を作り、#0031のアップロードはそれを使う。

### 決めるべき点（すべて決着。上の決定事項を参照）

1. **今の使い方との互換性**：`--bind 0.0.0.0`でマシン名（`http://devbox:4567`）からアクセスしている場合や、リバースプロキシやポート転送のサービスのドメインでアクセスしている場合は、この変更で403になる。次のどれにするか。
   - 案A（勧め）：全モードで検査する。ただし`os.Hostname()`の名前も既定で許可し、403の本文に「`--allowed-host <name>`で許可できる」と案内を出す。
   - 案B：`--no-password`のときだけ検査する。パスワード認証が有効なときはDNSリバインディングで読まれないので、互換性を優先する。
   - 案C：全モードで検査し、自動で許可する名前は足さない。
2. **`--allowed-host`の書き方**：カンマ区切りと、フラグの繰り返しの両方を受け付けるか。`*.example.com`のようなワイルドカードを認めるか（勧め：カンマ区切りと繰り返しを受け付け、ワイルドカードは認めない）。
3. **比べ方**：ポートは比べず、ホスト名だけを大文字と小文字を区別せずに比べる（攻撃者のページも同じポートで接続するため、ポートを比べても防御にならない）。末尾のドット（`localhost.`）は取り除いてから比べる。`Host`の無い要求（HTTP/1.0のクライアントなど）は、ブラウザからは来ないので通す。
4. **WebSocketの`Origin`**：`nhooyr.io/websocket`は、`InsecureSkipVerify`を外すと`Origin`のホストが`r.Host`と一致することを確かめる。`Host`の検査を先に通しているので、通常はこれで足りる。ただし、リバースプロキシが`Host`を書き換える構成（ブラウザの`Origin`は外のドメインで、catscopeが受ける`Host`は`127.0.0.1`）では一致しなくなり、WebSocketに接続できない。この構成も支えるなら、`--allowed-host`の名前を`OriginPatterns`にも渡す。

### テスト

- `Host`の検査は表形式のユニットテストで確かめる：`127.0.0.1:4567`、`[::1]:4567`、`localhost`、`app.localhost`、`LOCALHOST.`は通る。`evil.example:4567`は403。`--allowed-host`で指定した名前は通る。`Host`が空なら通る。
- `/`、`/file/`、`/api/lsdir/`、`/login`、`/assets/`、`/ws`のそれぞれで、許可しない`Host`が403になることを確かめる。
- WebSocketで、`Origin`が`Host`と違う接続が拒まれることを確かめる。
- e2eテストは`http://127.0.0.1:<port>`で接続しているので（`e2e/playwright.config.ts`）、影響しないはずである。通ることを確かめる。

### 実装の計画（2026-12-21のトリアージ）

#### 変えるファイル

- `hostcheck.go`（新規）：`hostCheckMiddleware(allowed, next http.Handler) http.Handler`と、`r.Host`を正規化して判定する`isAllowedHost`を置く。`auth.go`に置いてもよい。新しいファイルにするなら、`CLAUDE.md`の構成図にも加える。
- `hostcheck_test.go`（新規）：判定の表形式のテストと、エンドポイントごとの403のテスト。
- `main.go`：`--allowed-host`を定義し、許可する名前の一覧を組み立てる。123行目の`authMiddleware(auth, mux)`を`hostCheckMiddleware(allowed, authMiddleware(auth, mux))`にする。テストで本番と同じ順番を確かめられるよう、組み立てを`newHandler(topDir, watcher, auth, allowed)`のような関数に切り出す。
- `watcher.go`：281行目の`InsecureSkipVerify: true`を消す。決定点4しだいで`OriginPatterns`を渡す（そのときは`handleWebSocket`と`setupRoutes`の引数が増える）。
- `server_test.go`か`watcher_test.go`：`httptest.NewServer`と`websocket.Dial`（`DialOptions.HTTPHeader`で`Origin`を付ける）で、`Origin`の不一致が403になること、`Origin`が無いか一致すれば接続できることを確かめる。
- `doc/SPEC.md`：2.2の表に`--allowed-host`を、4.2に許可するホストと403を、3.4に`Origin`の検査を書く。
- `README.md`：オプションの表に`--allowed-host`を加える。「Binding to all interfaces」に、マシン名でアクセスするときの指定を書く。

#### 判定の手順

1. `r.Host`を使う（`r.Header.Get("Host")`ではない）。Goは絶対形式の要求（`GET http://evil.example/ HTTP/1.1`）では、URLのホストを`r.Host`に入れる（`net/http/request.go`の1149行目）。
2. `r.Host`が空なら通す。HTTP/1.1で`Host`の無い要求は、`net/http`がハンドラの前に400で返す（`net/http/server.go`の1022〜1023行目）。空になるのはHTTP/1.0の要求だけである。
3. `net.SplitHostPort`でポートを外す。ポートが無ければそのまま使い、`[::1]`の角括弧は外す。
4. 末尾の`.`を1つ外し、小文字にする。
5. `netip.ParseAddr`で解釈できれば、IPアドレスとして通す。
6. `localhost`か、`.localhost`で終わる名前なら通す。
7. 許可する名前の一覧に完全に一致すれば通す。
8. それ以外は、`slog.Warn`で`Host`を記録して403を返す。

#### WebSocketの`Origin`

- `go.mod`の`nhooyr.io/websocket v1.8.17`のソースは、`github.com/nhooyr/websocket-old`のタグ`v1.8.17`の`accept.go`にある。`InsecureSkipVerify`がfalseなら`authenticateOrigin`を呼ぶ（100〜110行目）。
- `Origin`が無ければ通す（212〜213行目）。あれば`strings.EqualFold(r.Host, u.Host)`で、`Origin`のホストとポートを`r.Host`と比べる。スキームは比べない（221行目）。`Origin: null`は403になる。#0031の決定4の、アップロードの`Origin`の規則と同じである。決定点4の「`Origin`のホストが`r.Host`と一致」は、正確にはポートまで含めた一致である。
- `OriginPatterns`は、`Origin`の`ホスト:ポート`に`filepath.Match`で当てる（226行目、240〜241行目）。名前だけのパターンは、ポートの付いた`Origin`には当たらない。
- 不一致のときは、ライブラリが403を返す（107行目）。そのあと`watcher.go`の284行目で`slog.Error`が出るので、`slog.Warn`に下げることを検討する。
- 二つの検査は役割が違う。DNSリバインディングでは`Origin`も`Host`も攻撃者のドメインで一致するので、防ぐのは`Host`の検査である。`Origin`の検査は、リバインディングを使わずに他のサイトから`ws://127.0.0.1:4567/ws`へ接続するのを防ぐ。

#### 決めるべき点による計画の違い

- 決定点1：
  - 案Aなら、`main.go`で`os.Hostname()`を一覧に加える（失敗したら加えずに続ける）。403の本文に`--allowed-host`の案内を書く。`--bind`に名前が渡されたとき（`net.Listen`は名前も解決するので、`--bind devbox`で起動できる）に、それも加えるかを合わせて決める。
  - 案Bなら、`auth.enabled`がfalseのときだけ`hostCheckMiddleware`を挟む。ただし、パスワード認証が有効でも、DNSリバインディングでパスワードを総当たりされうる（下の「チケットに無い点」）。`Origin`の検査は全モードで行う。
  - 案Cなら、一覧は`--allowed-host`だけになる。起動時の`--bind 0.0.0.0`の警告と並べて、`--allowed-host`の案内を出すとよい。
- 決定点2：
  - 繰り返しを受けるなら、`flag.Value`を実装した型（例：`hostListFlag`）を作る。カンマ区切りは`strings.Split`と`strings.TrimSpace`で分ける。
  - ワイルドカードを認めないなら、起動時に値を検証する。ホスト名に使えない文字（`*`、`?`、`[`、`\`、`:`、`/`など）を含めばエラーで終える。こうすれば、決定点4で`OriginPatterns`に渡したときに、`filepath.Match`のメタ文字として解釈されることもない。
- 決定点3：上の「判定の手順」が、勧めの比べ方を実装したものである。
- 決定点4：
  - `Host`を書き換えるプロキシを支えるなら、`--allowed-host`の名前ごとに`name`と`name:*`の2つを`OriginPatterns`に渡す。ポートの付いた`Origin`にも当たるようにするためである。
  - 支えないなら`OriginPatterns`は空のままにし、プロキシは`Host`を保つ必要があるとSPECに書く。

#### チケットに無かった点

- パスワード認証が有効でも、DNSリバインディングで読まれうる。
  - `/login`は認証が免除されており（`auth.go`の110行目）、`POST /login`には試行の回数の制限が無い（163〜201行目）。リバインディングしたページは、閲覧者のブラウザを通してパスワードを総当たりできる。
  - 当たれば、`catscope_session`が`evil.example`に発行され（191〜197行目）、すべてを読める。そのため、Descriptionの「パスワード認証が有効なとき」の評価は、パスワードが十分に強い場合に限られる。
- `--no-password`のときの`/ws`には、他のサイトから接続して監視を登録できる。
  - 存在しないパスは黙って無視され（`watcher.go`の312〜315行目）、存在すれば変更の通知が来るので、パスの有無の手がかりになる。
  - 監視の数に上限が無いので、inotifyの上限を使い切らせることもできる。
  - `Origin`の検査で、どちらも防げる。
- `Host`の検査は、応答を読まない他のサイトからの要求を防がない（例：`<img>`で`/preview/`のEPSを変換させる）。SPECには、DNSリバインディングへの対策だと書く。
- `httptest.NewRequest`は、`Host`を`example.com`にする（`net/http/httptest/httptest.go`の88行目）。`setupRoutes`の中で検査すると、`server_test.go`と`render_test.go`の既存のテストが403になる。外側に置けば影響しない。新しいテストでは`req.Host`を明示する。
- `Origin`の判定は#0031のアップロードと同じ規則なので、共通の関数（例：`sameOrigin(r *http.Request) bool`）にしてよい。先に入るほうで作り、後のほうで使う。

## Resolution

ブランチ`ticket/0032-validate-host-header`のコミットa7974b1で実装した（masterの7d04681から分岐）。

- `hostcheck.go`（新規）：`--allowed-host`の型（カンマ区切りと繰り返し）と値の検証、`Host`の正規化と判定、`hostCheckMiddleware`、#0031で使う`sameOrigin`。
- `server.go`：`newHandler`で`hostCheckMiddleware(allowed, authMiddleware(auth, mux))`と組み立てる。
- `main.go`：`--allowed-host`を加え、`flag.Parse`の直後に検証する（無効な値は終了コード1）。
- `watcher.go`：`InsecureSkipVerify`をやめ、`sameOrigin`で確かめてから`websocket.Accept`を呼ぶ。拒んだときのログは`slog.Warn`で、`Origin`、`Host`、プロキシで`Host`を引き継ぐ必要があることを書く。
- テスト：`hostcheck_test.go`（新規）と`watcher_test.go`に11件。判定の表、`--allowed-host`の正常な値と18種の無効な値、エンドポイントごとの403、生のTCPでの絶対形式の要求とHTTP/1.0、`sameOrigin`の表、WebSocketの`Origin`（他のサイト、`null`、DNSリバインディング、`Host`を書き換えるプロキシ）。
- 文書：`doc/SPEC.md`（2.2、3.4、4.3を新設、11.7）、`README.md`（オプションの表と「Allowed host names」の節）、`CLAUDE.md`（構成図とKey Design Decisions）。
- チケットとの違い（評価役がどれも認めた）：ポートが数字でない`Host`も拒む。WebSocketは`sameOrigin`で先に拒み、ライブラリの検査も残す。無効な`--allowed-host`では`--version`も終了コード1になる。`watcher.go`の既存の構造体の揃えがgofmtで直った。
- 既存の問題（この変更とは無関係で、masterでも起きる）：`go vet ./...`と`go test ./...`は`examples/code/sample.c`のため失敗するので、ルートのパッケージ（`go vet .`、`go test .`）で確かめた。e2eの`tests/font-selector.spec.ts:45`はmasterでも失敗する。

Evaluator: PASS — Sonnet evaluator (ticket:ticket-evaluator; Codex CLI not logged in). Ran gofmt on changed files, `go vet .`, `go test -count=1 .`, `go test -race` on the new tests, `go build`, e2e 61 passed / 1 pre-existing failure (font-selector.spec.ts:45, also fails on master), and manual Host/Origin bypass attempts against a built binary (all rejected or harmless).
human-review: recommended — security-sensitive Host/Origin handling and user-visible compatibility change (FQDN and proxy domains need `--allowed-host`; Host-rewriting proxies break WebSocket).
Review-state: ready-to-apply
