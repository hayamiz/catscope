---
title: faviconが無く、ブラウザが/favicon.icoを取りにいって404になる
type: enhancement
priority: low
status: resolved
created: 2026-12-23
updated: 2026-12-23
---

## Description

### 背景

#0042のPDFの確認（2026-12-23）で、Chromeの開発者ツールのConsoleに`favicon.ico`の404が出ていた。`frontend/index.html`と`frontend/login.html`はアイコンを指定していないため、ブラウザは`/favicon.ico`を取りにいく。このパスは`GET /`の処理に入って404になる（パスワードを使う設定では、ログイン前は401になる）。

### 問題

- ページを開くたびにConsoleにエラーが1件出て、ほかのエラーを探すときの邪魔になる。
- タブにアイコンが無く、多くのタブを開いているときにcatscopeのタブを見分けにくい。

### 直し方（案）

起動時のバナー（`main.go`の`banner`）にある猫の顔`=^..^=`と、罫線文字の`Catscope`をもとにしたfaviconを足す。

- 図案はSVGで作り、`frontend/icons/`に置く。`/assets/`はログイン前も配信されるので、ログインページにも出せる。
- `index.html`と`login.html`の`<head>`に`<link rel="icon" href="/assets/icons/favicon.svg" type="image/svg+xml">`を足す。
- 色はヘッダの`#008CBA`に合わせる。16pxのタブでも形が読めるようにする。
- `doc/SPEC.md`の`/assets/icons/`の表と、フロントエンドの節に書き足す。

### 決めること

- 図案：いくつかの案をlocal-pageで並べて比べ、選ぶ。→ 案Aに決めた（`## Implementation Notes`）。
- SVGのfaviconを表示しないブラウザのために、PNGや`/favicon.ico`も用意するか（対応の状況は実装のときに確かめる）。

### 確かめ方

- 単体テスト：`/assets/icons/favicon.svg`が`image/svg+xml`で返り、ログイン前も取得できること。
- e2e：`link[rel=icon]`がfaviconを指し、その取得が200になること。Consoleに`favicon.ico`の404が出ないこと。

### 関連

- #0042（その確認のときに見つかった）

## Implementation Notes

### 決定事項（2026-12-23）

1. 図案は案A「顔文字を2段に組み直す」にする。`=^..^=`の耳（`^ ^`）を上の段に、目（`..`）とひげ（`= =`）を下の段に置き、背景はヘッダと同じ青（`#008CBA`）の角の丸い四角にする。
   - 5つの案をlocal-pageで並べ、タブで見分けやすいか、16pxで形が読めるか、バナーとのつながりの3つの観点で比べて選んだ。
   - ほかの案は、B（端末の黒を背景にしたドット絵。勧めとして出した）、C（罫線文字のCに耳）、D（猫の頭のルーペ）、E（猫の頭のシルエット）だった。
2. 案Aの弱い点は、高解像度でない画面の16pxで、目とひげが横一列に詰まって見えること。実装のときに16pxで見直し、必要なら目とひげの間を空ける。
   - → triage（同日）：ユーザは比べたページで16pxと等倍の画素の見え方を確かめて選んだので、SVGはそのまま使い、目とひげの間は変えない。

比べたときの案AのSVG（viewBoxは32×32）：

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#008CBA"/><path d="M4.5 14 9 6 13.5 14M18.5 14 23 6 27.5 14" fill="none" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/><path d="M2 19H8M2 23H8M24 19H30M24 23H30" stroke="#fff" stroke-width="2"/><circle cx="12" cy="21" r="2.4" fill="#fff"/><circle cx="20" cy="21" r="2.4" fill="#fff"/></svg>
```

### 残る判断

- SVGのfaviconを表示しないブラウザのためにPNGや`/favicon.ico`も用意するかは、実装のときに対応の状況を確かめて決める。→ triageでSVGだけにすると決めた（下の計画）。

### 実装の計画（triage、2026-12-23）

- サーバのコードは変えない。`handleAssets`は拡張子で型を決めるので、`favicon.svg`は`image/svg+xml`で返る。`authMiddleware`は`/assets/`をログイン前も通す。`index.html`・`login.html`・`/assets/`にCSPは無く、faviconを妨げない。
- `frontend/icons/favicon.svg`に案AのSVGをそのまま置き、`index.html`と`login.html`の`<head>`に`<link rel="icon" href="/assets/icons/favicon.svg" type="image/svg+xml">`を足す。
- 代わりの画像は作らず、SVGだけにする。Chrome・Edge・Firefoxと新しいSafariはSVGのfaviconを表示し、`<link rel="icon">`があれば`/favicon.ico`を取りにいかない（Safariが対応した版は実装のときに確かめる）。PNGを足すと、ラスタ化の道具で作ったバイナリを置いてSVGとそろえ続けることになり、`/favicon.ico`を足すと、ルートとログイン前に通すパスの追加が要る。SVGに対応しないブラウザではアイコンが出ず、`/favicon.ico`が404（パスワードを使う設定では401）になるが、害は無い。
- `doc/SPEC.md`：3.5節の表の`/assets/icons/`にfaviconを書き、`/assets/`がログイン前も配信されることと、型が拡張子で決まることを書き足す。7.1節にfaviconの行を、10.1節の一覧に`favicon.svg`を足す。必要なら9.2節の色の表と11.1節の確認項目にも足す。
- 単体テスト（`server_test.go`）：パスワードあり・セッション無しの`setupTestHandler`で、`/assets/icons/favicon.svg`が200・`image/svg+xml`で返ること。`GET /`と`GET /login`の本文にlinkがあること。
- e2e（`e2e/tests/favicon.spec.ts`）：メインページとログインページ（`uploadBaseURL`、セッション無し）で`link[rel=icon]`がfaviconを指し、`page.request.get`で200・`image/svg+xml`になること。headlessのChromiumはfaviconを取りにいかないことがあるので、Consoleに`favicon.ico`の404が出ないことの確認は補助とし、linkの確認で直したことを確かめる。

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 6 (frontend/icons/favicon.svg, frontend/index.html, frontend/login.html, doc/SPEC.md, server_test.go, e2e/tests/favicon.spec.ts)
- Fix strategy: worktree
- Notes: 図案は案Aに決まっており、`/assets/`はログイン前も`image/svg+xml`で配信されるので、SVGを置いて2つのHTMLにlinkを足すだけで直る。代わりの画像（PNGや`/favicon.ico`）は作らない。変更は小さいが、資産・HTML・SPEC・新しいe2eにまたがるのでworktreeにする。

## Resolution

- `frontend/icons/favicon.svg`を足した。案AのSVGをそのまま使った（決定事項のSVGと同じ内容）。
- `frontend/index.html`と`frontend/login.html`の`<head>`に`<link rel="icon" href="/assets/icons/favicon.svg" type="image/svg+xml">`を足した。サーバのコードは変えていない。
- 代わりの画像（PNGや`/favicon.ico`）は作らなかった（実装の計画のとおり）。
- `doc/SPEC.md`：3.5節（`/assets/icons/`にfavicon。型は拡張子で決まること、`/assets/`はログイン前も配信されるがHostの検査は受けること、無い資産は404になること）、7.1節（faviconの行）、9.2節（色の表にfavicon）、10.1節（一覧に`favicon.svg`）、11.1節（確認項目）。
- テスト：
  - `server_test.go`：`TestFaviconAsset`（パスワードあり・セッション無しで、`favicon.svg`が200・`image/svg+xml`・本文が`<svg`で始まる。無いアイコンは404）、`TestFaviconLink`（`GET /`と`GET /login`の本文にlinkがある）。
  - `e2e/tests/favicon.spec.ts`：メインページとログインページ（セッション無し）で、`link[rel="icon"]`が1つあり、hrefとtypeが正しく、その取得が200・`image/svg+xml`になること。補助として、`/favicon.ico`の失敗とConsoleのエラーが無いこと。
  - 実装者は、HTMLの変更を外すとe2eの2件と`TestFaviconLink`が失敗することを確かめた。
- 実装者の検証：`make lint`と`go test ./...`が通り、e2eは107件すべて成功した。
- 残る点（ブロックしない）：
  - 実際のブラウザのタブでの見え方は、まだ確かめていない（headlessのChromiumはfaviconを取りにいかないことがある）。
  - SPECの10.1節の一覧には、以前から`code.svg`と`login.html`が無い（今回は触れていない）。

Evaluator: PASS — Sonnet評価役（`ticket:ticket-evaluator`。Codex CLIはログインしていないため使えなかった）。評価役が自分で`make lint`、`go test ./...`、`go test -count=1 -run Favicon -v ./...`、e2e（ポート4615と4616、107件すべて成功）を実行した。
human-review: recommended（評価役はoptionalと返したが、タブのアイコンが変わる利用者に見える変更なので、optionalの条件に当たらずrecommendedとした）
Review-state: awaiting-review
Applied: 2026-12-23、`/ticket-review`を通さずに`/ticket-apply`で取り込んだ（ユーザがテスト以外の差分を見て確認した。図案は比較のページで選んだ案A）。
