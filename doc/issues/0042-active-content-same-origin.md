---
title: 信頼できないHTML・XHTML・XML・SVGをプレビューまたは開くと、catscopeと同一オリジンでスクリプトが実行される
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ファイル配信（`/file/`、`/preview/`、`/render/`）とフロントエンドのプレビュー。パス検査を担当したレビュアーとXSSを担当したレビュアーが、それぞれ独立に同じ問題を見つけた。

### 問題

`/file/`と`/preview/`は、ユーザのファイルを自身のContent-Typeで、CSP・sandbox・`nosniff`なしに配信している。フロントエンドは、画像・PDF以外のファイルを`sandbox`属性のない同一オリジンのiframeで読み込む。このため、信頼できないファイルの中のスクリプトがcatscopeのオリジンで、ユーザのセッションを使って実行される。

1. HTML系：`.html`、`.htm`、`.shtml`は`text/html`で配信される（`server.go`の97〜98行目と150〜151行目、`mimetype.go`の対応表、システムのMIME表）。`frontend/js/app.js`の375〜386行目（既定のraw表示）が`/preview/<path>`を`sandbox`なしのiframeに入れる。`.xml`はXHTML名前空間の`<script>`を含むと`application/xml`でも実行される。
2. SVG：`.svg`は`image/svg+xml`で配信される（`server.go`の144〜148行目）。プレビューウィンドウの`<img>`では実行されないが、アドレスバー、リンク、新しいタブなどで文書として開くと実行される。
3. Markdownのリンク経由（xss-3）：`render.go`の`bluemonday`のUGCPolicyは相対リンクを残すため、`[report](/file/evil.html)`や`[figure](/preview/evil.svg)`は通常のリンクになる。pretty-print表示の`/render/`のiframe（`app.js`の344〜351行目、sandboxなし、`/render/`にCSPなし）内でクリックすると、同一オリジンのiframeが生ファイルに遷移して実行される。また`UGCPolicy`は`<img src="http://…">`も残すため、Markdownを開くだけで外部ホストへリクエストが飛ぶ（CSPの`img-src`による制限なし）。`/render/`の出力を守るのはサニタイザとエスケープだけで、二重の防御がない。
4. MIME推定の偶然に依存した安全性（xss-4）：ブラウザが描画しない型は`isLikelyText`（`mimetype.go`の74〜103行目）がテキストと判定した場合だけ`text/plain`に落とされる。0x7F（DEL）はXML 1.0で有効な文字だがバイナリと判定されるため、DELを1バイト加えた`.xhtml`は`application/xhtml+xml`のまま配信され、実行される。先頭8KBに制御文字があるか、先頭の読み込みが空の場合も同じである。システムの`/etc/mime.types`にあるスクリプト実行可能な型すべての安全性が、攻撃者が制御できるテキスト判定に依存している。

### 再現と根拠

XSS担当のレビュアーがChromiumをPlaywrightで操作して再現した（ブラウザ実行で確認済み）。パス検査担当のレビュアーはレスポンスヘッダのみ再現し、iframe内の実行はコードから導いた。

- `RAW evil.html -> ["html:/preview/evil.html:origin=http://127.0.0.1:4741","read:TOPSECRET-123"]`（`evil.htm`と`evil.shtml`も同じ）。スクリプトが`fetch("/file/...")`でTOP_DIR内のファイルを読めた。
- `RAW evil.xml -> ["xml:/preview/evil.xml"]`（`<h:script xmlns:h="http://www.w3.org/1999/xhtml">`を使用）。
- `NAVIGATE /file/evil.svg -> ["svg:/file/evil.svg","svg-fo"]`（`/preview/evil.svg`も同じ）。
- パスワード認証と`--allow-upload`を有効にしたサーバ：`AUTH+UPLOAD pwn-upload.html (:4743) -> ["upload-status:201"]`。スクリプトがTOP_DIRに`planted-by-xss.txt`を作成した。
- Markdownリンク：`MD link click (/file/evil.html inside render iframe) -> ["html:/file/evil.html:origin=http://127.0.0.1:4741","read:TOPSECRET-123"]`。`link.md`をpretty-printで開くと、外部画像`http://127.0.0.1:4749/track.png`へのリクエストがログに残った。
- DEL：`curl -I /file/plain.xhtml`は`text/plain; charset=utf-8`、同じ内容に0x7Fを1バイト足した`/file/evil.xhtml`は`application/xhtml+xml`。`RAW evil.xhtml -> ["xhtml-DEL:/preview/evil.xhtml"]`、`RAW plain.xhtml -> null`。
- `curl -D- http://127.0.0.1:4701/file/x.html`のヘッダは`Accept-Ranges, Content-Length, Content-Type: text/html; charset=utf-8, Last-Modified, Date`のみ。`/preview/x.html`も同じ。

### 影響

- 前提条件：攻撃者が影響できるファイルがTOP_DIRにあること（git clone、展開したアーカイブ、ダウンロードしたデータ、ビルド出力、他のユーザのアップロード）。ユーザがツリーでクリックするか、`/file/`のURLを開く。Markdownの場合はさらにリンクを1回クリックする。パスワード認証が有効でも成立する。
- 得られるもの：TOP_DIR配下の全ファイルの読み出しと外部への送信（CSPがないため）、UIの書き換え（`window.parent`経由）。`--allow-upload`が有効なら、`.bashrc`、`.git/hooks/*`、ソースファイルなどの作成・上書きができ、サーバ上のコード実行につながる（TOP_DIRがホームやリポジトリの場合）。HttpOnlyのcookieは、リクエストが同一オリジンから出るため防御にならない。#0041と組み合わせると、TOP_DIR外のファイルの読み出しまで進む。

### 直し方の案

- 案A：`/file/`、`/preview/`、`/save/`の応答に`X-Content-Type-Options: nosniff`と`Content-Security-Policy`（例：`sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:`、`allow-scripts`なし。PDFはChromeのビューアのためsandboxを外す）を付ける。iframeを`sandbox="allow-same-origin"`にすれば、`injectFontIntoIframe`や`attachIframeDropGuard`が使う`contentDocument`への注入を保てる（`allow-scripts`とは併用しない）。
- 案B：マークアップ型（`.html`、`.htm`、`.shtml`、`.xml`、`.xhtml`、`.svg`）を`/preview/`では`text/plain`で配信する。rawテキスト表示という意図に合う。
- 案C：許可リスト方式にして、インラインで配信する型（text/plain、既知の画像、PDFなど）以外は`application/octet-stream`と`Content-Disposition: attachment`にする。MIME判定の偶然に依存しなくなる。
- `/render/`には`default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'; sandbox allow-same-origin`を付け、Markdownのリンクは`AddTargetBlankToFullyQualifiedLinks(true)`と`RequireNoReferrerOnLinks(true)`でiframeの外で開く。外部画像を許可するかは明示的に決める。
- 決定内容をSPEC.mdの第4節に記す。`.html`、`.xml`、`.svg`のスクリプトが実行されないことを確かめるPlaywrightのテストを追加する（#0069）。

### 関連

- 関連ファイル：`server.go`、`mimetype.go`、`render.go`、`frontend/js/app.js`
- 関連チケット：#0043（共通のセキュリティヘッダ）、#0041、#0069、#0021（XMLのプレビュー）
- 所見の記録：xss-1、xss-3、xss-4、paths-2。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/xss.md`と`paths.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
