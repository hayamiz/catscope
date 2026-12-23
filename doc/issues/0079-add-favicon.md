---
title: faviconが無く、ブラウザが/favicon.icoを取りにいって404になる
type: enhancement
priority: low
status: open
created: 2026-12-23
updated: 2026-12-23
---

## Description

### 背景

#0042のPDFの確認（2026-12-23）で、Chromeの開発者ツールのConsoleに`favicon.ico`の404が出ていた。`frontend/index.html`と`frontend/login.html`はアイコンを指定していないため、ブラウザは`/favicon.ico`を取りにいく。このパスは`GET /`の処理に入って404になる（ログイン前は`/login`への転送になる）。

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

比べたときの案AのSVG（viewBoxは32×32）：

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#008CBA"/><path d="M4.5 14 9 6 13.5 14M18.5 14 23 6 27.5 14" fill="none" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/><path d="M2 19H8M2 23H8M24 19H30M24 23H30" stroke="#fff" stroke-width="2"/><circle cx="12" cy="21" r="2.4" fill="#fff"/><circle cx="20" cy="21" r="2.4" fill="#fff"/></svg>
```

### 残る判断

- SVGのfaviconを表示しないブラウザのためにPNGや`/favicon.ico`も用意するかは、実装のときに対応の状況を確かめて決める。
