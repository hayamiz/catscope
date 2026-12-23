---
title: 信頼できないHTML・XHTML・XML・SVGをプレビューまたは開くと、catscopeと同一オリジンでスクリプトが実行される
type: bug
priority: high
status: resolved
created: 2026-12-21
updated: 2026-12-23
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

## Triage

- Complexity: medium
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 9-10 (server.go, mimetype.go, render.go, frontend/js/app.js, doc/SPEC.md, server_test.go, render_test.go, mimetype_test.go, e2e/tests/active-content.spec.ts)
- Fix strategy: worktree
- Notes: `nosniff`とCSPの`sandbox allow-same-origin`（`allow-scripts`なし）で防ぐ方針は固まる。ただし、プレビューでHTMLを描画するかソースを表示するか、新しいタブで開いたHTMLを描画するか、Markdownの外部画像を読み込むかで、利用者に見える挙動が大きく変わり、仕様にも定めがない。

## Implementation Notes

### 調査結果（HEAD 83fc36a）

**配信の経路**

- `/file/`は`server.go`の`handleFile`、`/preview/`は`handlePreview`。どちらも`mimeTypeForFilePath`でContent-Typeを決め、`http.ServeFile`で返す。CSPも`nosniff`もない。`/preview/`の`.svg`は`image/svg+xml`に固定され、`.eps`はPNGに変換される。
- `/render/`は`render.go`の`handleRender`。`nosniff`は付くがCSPはなく、守りは`bluemonday.UGCPolicy()`だけである。
- `mimetype.go`の`mimeTypeForFilePath`は、`isBrowserRenderable`の許可リスト（`text/*`、`image/*`、`application/pdf`、json、xml、javascript）以外の型だけを、`isLikelyText`でtext/plainに落とす。`isLikelyText`はDEL（0x7F）、先頭8KBの制御文字、空の読み込みでfalseになり、`.xhtml`（`application/xhtml+xml`）がこの穴を通る。

**フロントエンドでiframeの中に触る所**

- `injectFontIntoIframe`（`frontend/js/app.js`の92〜107行目）が`contentDocument`にstyleを足す。呼ぶのは、生表示のiframeのonload、pretty-printのiframeのonload、フォントの変更時の3か所。
- `attachIframeDropGuard`（2222〜2252行目）が`contentDocument`にドラッグとドロップのリスナを付ける。親のJSから付けるので、子の文書のスクリプトが止まっていても動く。
- ほかに`contentDocument`と`contentWindow`を読む所はない。
- 画像（SVGを含む）とEPSは`<img>`、PDFは別の枝のiframe（フォントとドロップのフックなし）、CSVとコピーと監視は`fetch("/file/...")`で読む。fetchはレスポンスのCSPの影響を受けない。それ以外は同一オリジンのiframeで`/preview/`を読む。

**CSPのsandboxとiframeの関係**

- レスポンスのCSPの`sandbox`は、`allow-same-origin`がないと文書を不透明なオリジンにし、親から`contentDocument`を読めなくなる（フォントの注入とドロップのガードが壊れる）。そのため`allow-same-origin`を付け、`allow-scripts`は付けない。この組み合わせでスクリプトは動かず、親からの`contentDocument`の操作は保てる。
- CSPの`sandbox`は新しいタブで開いた文書にも効く。iframeの`sandbox`属性だけでは、`/file/evil.html`や`/file/evil.svg`を直接開く経路を守れない。
- ChromeのPDFビューアはCSPのsandboxとiframeのsandboxで描画に失敗するため、PDFには両方とも付けない。

**案ごとの評価**

- 案A（CSPのsandboxと`nosniff`）：防御の本体。`/file/`、`/preview/`、`/save/`、`/render/`が対象。
- 案B（マークアップの型を`/preview/`でtext/plain）：プレビューの生表示がソースの表示になり、#0021の期待にも合う。単独では`/file/`を直接開く経路を守れないので、案Aに重ねる。
- 案C（許可リスト以外は`application/octet-stream`と`attachment`）：最も堅いが、拡張子のないテキストなど既存のプレビューが変わり、`unknown-extension.spec.ts`と衝突する。

### 実装計画（推奨の既定値の場合）

1. `server.go`に、`nosniff`とCSPを付ける共通の関数を足す。`application/pdf`以外には`Content-Security-Policy: sandbox allow-same-origin; default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; media-src 'self'`を付け、PDFには付けない。`handleFile`、`handlePreview`（SVGとEPSの枝を含む）に適用し、`handleSave`には`nosniff`を付ける。
2. `mimetype.go`：`/preview/`だけ、`.html`、`.htm`、`.shtml`、`.xhtml`、`.xht`、`.xml`、`.xsl`、`.xslt`を`text/plain; charset=utf-8`にする（`.svg`は`<img>`で表示するので除く）。`isLikelyText`に頼らない拡張子による判定にして、DELの穴を塞ぐ。`/file/`の型は変えず、CSPで守る。
3. `render.go`：`/render/`に`Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'`を付ける。`sandbox`は付けない（付けると`target="_blank"`のリンクに`allow-popups`が必要になる。`default-src 'none'`でスクリプトは止まる）。サニタイザに`AddTargetBlankToFullyQualifiedLinks(true)`と`RequireNoReferrerOnLinks(true)`を付け、外部のリンクを新しいタブで開く。相対リンクはiframeの中で移り、移った先は`/file/`のCSPで守られる。
4. `frontend/js/app.js`（多層の防御）：テキストのiframeに`sandbox="allow-same-origin"`を付ける。`/render/`のiframeには、リンクのために`allow-popups allow-popups-to-escape-sandbox`も足す。PDFのiframeには付けない。
5. `doc/SPEC.md`：3.2節の各エンドポイントのヘッダ、SVGの「Served as-is」の記述、4節のアクティブコンテンツへの対策、5節の`/preview/`でのマークアップの型の扱い、7.4.3節のHTMLがソースの表示になることを書く。

### 決めること

1. プレビューの生表示での`.html`、`.htm`、`.shtml`、`.xhtml`、`.xml`：ソースを表示する（推奨。生表示というトグルの意図と#0021に合い、MIMEの推定に左右されない）か、スクリプトを止めたうえでページとして描画するか。
2. `/file/`（新しいタブで直接開く）の`.html`など：スクリプトと外部への通信を止めて描画する（推奨。HTMLのレポートを新しいタブで見る用途が残る。スクリプトに頼るページは崩れる）か、ソースを表示するか、ダウンロードさせるか。
3. Markdownの外部画像：読み込まない（推奨。開くだけで外部に要求が飛ぶ追跡を塞ぐ。READMEのバッジや外部の図は表示されなくなる）か、`https:`だけ許すか、すべて許すか。
4. Markdownのリンク：外部のリンクは新しいタブ、相対リンクはiframeの中で移る（推奨）か、すべて新しいタブで開くか。
5. PDF：CSPもiframeのsandboxも付けない（`nosniff`だけ）。判断というより、Chromeで描画できることの確認事項である。

### 決定事項（2026-12-23の聞き取り）

すべて推奨の既定値とした。

1. プレビューの生表示：`.html`、`.htm`、`.shtml`、`.xhtml`、`.xht`、`.xml`、`.xsl`、`.xslt`は`/preview/`で`text/plain`として配信し、ソースを表示する。
2. `/file/`を新しいタブで直接開いたとき：型は変えず、CSPの`sandbox allow-same-origin`でスクリプトと外部への通信を止めて描画する。
3. Markdownの外部画像：読み込まない（`/render/`のCSPを`img-src 'self' data:`にする）。
4. Markdownのリンク：外部のリンクは新しいタブ（`target="_blank"`と`rel="noreferrer"`）、相対リンクはiframeの中で移る。
5. PDF：CSPもiframeのsandboxも付けず、`nosniff`だけにする。Chromeで描画できることを確かめる。

### テスト

- `server_test.go`：`/file/x.html`、`/file/x.svg`、`/preview/x.svg`、`/preview/x.html`、DELを含む`.xhtml`が`nosniff`とCSPのsandboxを返すこと、`.pdf`にはCSPが付かないこと、`/preview/x.html`と`/preview/x.xhtml`が`text/plain`になること、`/save/`に`nosniff`が付くこと。
- `mimetype_test.go`：DELを含む`.xhtml`、空の`.xhtml`、`.shtml`。
- `render_test.go`：`/render/`のCSPのヘッダ、外部のリンクに`target="_blank"`と`rel`が付くこと。
- e2e（新規の`e2e/tests/active-content.spec.ts`。#0069と関係する）：`.html`と`.svg`を`/file/`で開いてもスクリプトが動かないこと、`.html`をプレビューの生表示に入れてもスクリプトが動かないこと、Markdownの相対リンクを押しても`/file/evil.html`のスクリプトが動かないこと。既存の`font-selector.spec.ts`、`upload.spec.ts`（iframeへのドロップ）、`render-toggle.spec.ts`、`unknown-extension.spec.ts`が通ること。
- 手動：ChromeでPDFのプレビューが描画されること。

### 未確定事項とリスク

- Playwrightの`frame.evaluate`が、CSPのsandboxの付いたフレームで動くか（`upload.spec.ts`の631〜637行目）。
- #0043（共通のセキュリティヘッダ）とヘッダが重なる。#0043を後で入れるときに、この変更と整合させる。
- `/file/`で開いたSVGは、CSPの`default-src 'none'`でSVGの中の外部参照が欠ける。`style-src 'unsafe-inline'`で中の`<style>`は残る。

## Resolution

ブランチ`ticket/0042-active-content-same-origin`のコミットc6af2e8、8e2e9c9、f46c560で実装した（18ファイル、770行の追加と10行の削除）。

- `server.go`：`setFileSecurityHeaders`を足し、`/file/`と`/preview/`のすべての応答（SVGとEPSの枝を含む）に`X-Content-Type-Options: nosniff`と`Content-Security-Policy: sandbox allow-same-origin; default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; font-src 'self'; media-src 'self'`を付ける。`allow-scripts`は付けない。PDFには`nosniff`だけを付ける。`/save/`にも`nosniff`を付けた。
- `mimetype.go`：コードを足しただけで、既存の関数は変えていない。`previewSourceExtensions`と`previewMIMETypeForFilePath`を足し、`/preview/`では`.html`、`.htm`、`.shtml`、`.xhtml`、`.xhtm`、`.xht`、`.xml`、`.xsl`、`.xslt`を、拡張子だけで（大文字と小文字を区別せず）`text/plain; charset=utf-8`にする。`/file/`の型は変えていない。
- `render.go`：`/render/`の応答に`Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'`を付けた（`sandbox`は付けない）。Markdownの他のホストへのリンクには`target="_blank"`と`rel="nofollow noreferrer noopener"`が付き、相対リンクはiframeの中で移る。
- `frontend/js/app.js`：生表示のiframeに`sandbox="allow-same-origin"`、`/render/`のiframeに`sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"`を付けた。PDFのiframeには付けていない。既存の機能とe2eは壊れなかった。
- `doc/SPEC.md`：3.2節の4つのエンドポイントのヘッダ、SVGの記述、新しい4.6節「Active Content in Served Files」、5.1節の注、新しい5.2節「Markup Shown as Source in Previews」、7.4.3節、プレビューのiframeの注、11.3節と11.7節の確認項目。CLAUDE.mdの「SVG Handling」は型も中身も変わらないので、そのままとした。
- 決定事項からの違い：
  - `/file/`と`/preview/`のCSPに`font-src 'self'`を足した。足さないと、`injectFontIntoIframe`が生表示のiframeに足す`/assets/fonts/`のフォントが`default-src 'none'`で止まる。同じオリジンだけなので、外への通信の道にはならない。
  - システムのmime.typesが`application/xhtml+xml`に対応づける`.xhtm`を、ソースを表示する拡張子に足した。
  - e2eの素材を`e2e/testdata/active-content/`に置いたので、既定のe2eのサーバのツリーにこのディレクトリが出る。ルートの一覧に頼る既存のテストは無かった。
- テスト：
  - Goの関数を10個足した。
    - `server_test.go`：`TestFileSecurityHeaders`（`/file/`と`/preview/`で、html、htm、shtml、xml、DELを含むxhtml、空のxhtml、svg、txt、png、pdfの20件）、`TestFileSecurityHeaders_FileKeepsMarkupType`、`TestFileSecurityHeaders_PreviewEPS`、`TestHandleSave_Nosniff`、`TestSetFileSecurityHeaders`（9件）、`TestFileContentSecurityPolicy`、`TestHandlePreviewAndSaveStatusCodes`（TOP_DIRの外へのシンボリックリンクの403と、404の9件）。
    - `mimetype_test.go`：`TestPreviewMIMETypeForFilePath`（17件）。
    - `render_test.go`：`TestHandleRenderContentSecurityPolicy`（4件）、`TestHandleRenderMarkdownLinks`（3件）。
  - 新しいe2eの`e2e/tests/active-content.spec.ts`（17件）：
    - html、htm、shtml、xml（XHTMLの名前空間の`<script>`）、xhtml（DELを含む）の生表示がソースを表示し、スクリプトが動かないこと。
    - 同じ5つを`/file/`で直接開いてもスクリプトが動かないこと。`/file/evil.html`はページとして描画されること。
    - `evil.svg`を`/file/`と`/preview/`で開いてもスクリプトが動かないこと。
    - `/render/`のiframeの中でMarkdownの相対リンクを押しても`evil.html`のスクリプトが動かないこと。
    - Markdownが外部の`<img>`を読み込まないこと。
    - sandboxの付いたプレビューでも足したフォントが読み込まれること。
    - PDFのiframeにsandboxが無く、PDFの応答が`nosniff`だけでCSPが無いこと。
  - 実装者は、修正を外した状態で17件のうち15件が失敗することを確かめた。通った2件（ページとして描画されること、フォント）は、退行を防ぐためのテストである。
- 実装者の検証：`make lint`、`go test ./...`が通り、e2eは105件すべて成功した（font-selector、upload（iframeへのドロップ）、render-toggle、unknown-extensionを含む）。
- 残る点（ブロックしない）：
  - PDFのプレビューが実際のChromeで描画されることは、手で確かめる必要がある（ヘッドレスのChromiumにはPDFのビューアが無い）。→ 2026-12-23、取り込み後のmasterで確かめた。デスクトップ版Chromeで、プレビューの窓に2つのPDF（1ページと23ページ）がChromeのPDFビューアで描画され、ConsoleにCSPのエラーは出なかった。`/preview/`と`/file/`のPDFの応答は、`Content-Type: application/pdf`と`nosniff`だけで、CSPは付いていなかった（curlで確認）。
  - #0043（共通のセキュリティヘッダ）を入れるときに、ここで付けたヘッダと整合させる。
  - 生表示のマークアップは`charset=utf-8`のtext/plainになるので、UTF-8でないXMLは生表示で文字化けする。
  - Markdownの相対パスの画像が`/render/...`に解決されて画像にならないのは、既存の不具合で、今回は触れていない。
  - EPSの501の応答には`nosniff`が無い。決まったJSONで、利用者の内容は含まない。

Evaluator: PASS — Sonnet評価役（`ticket:ticket-evaluator`。Codex CLIはログインしていないため使えなかった）。
- 評価役が自分で実行したもの：`make lint`、`go test -count=1 ./...`、e2e（ポート4603と4604、105件すべて成功）。
- 手で起動したサーバ（ポート4605、確認の後に停止）にcurlで、回避の手口を試した。いずれも防がれた。
  - 大文字と混在の拡張子（`EVIL.HTML`、`evil.Svg`、`x.XHTML`）、二重の拡張子（`x.html.txt`、`x.txt.html`）、`.svgz`、`.mht`、`.mhtml`、拡張子の無いHTML、`<?xml-stylesheet?>`を含むXMLと`.xsl`。
  - HEAD、Rangeの要求（206）、末尾の`/`、クエリ、`;`、`%2e`、`../`、`%2e%2e/`。200のすべての応答に`nosniff`とCSPがあった。
  - `/render/`に渡したHTMLとSVGと拡張子の無いファイルは、chromaでエスケープされたソースになった。
  - Markdownの生の`<script>`、`<base>`、`<meta>`、`<form>`、`<svg onload>`、`javascript:`と`data:`のリンク、生のHTMLの`<a target=_self>`は落とされた。外部の画像とプロトコル相対の画像はHTMLに残るが、CSPの`img-src 'self' data:`で読み込まれない。
- ファイルの中身を返す経路は`/file/`、`/preview/`、`/render/`、`/save/`だけで、`handlePreview`の`ServeFile`の呼び出しはすべて`setFileSecurityHeaders`を通ることを確かめた。
- `font-src 'self'`、`.xhtm`、`media-src 'self'`の追加は妥当と判断した。
- 一時のworktreeでmasterの3つのGoのファイルに戻すと、テストは新しい関数を参照しているためコンパイルできずに失敗した（どの検査が失敗するかの個別の確認にはならない）。

human-review: recommended（セキュリティに関わる変更で、HTMLとXMLが生表示でソースになり、Markdownの外部の画像が止まるという見える挙動の変化がある）

Review-state: ready-to-apply
