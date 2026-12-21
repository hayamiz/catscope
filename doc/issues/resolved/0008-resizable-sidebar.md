---
title: サイドバーの幅を変えるドラッグハンドルを実装する
type: feature
priority: medium
status: resolved
created: 2026-04-17
updated: 2026-04-18
---

## Description

SPEC（9.1節）は、サイドバーの幅を300pxで**変更可能**と定めているが、リサイズ用のハンドルはまだ実装されていない。利用者がサイドバーの右端をドラッグして、幅を調整できるようにする。

### 背景

これはSPECで唯一残っている未実装の項目である（9.1節で❌と記されている）。ほかのSPECの項目はすべて実装済み（✅）か、一部実装（⚠️）であり、9節全体が⚠️なのは、この1つの機能が欠けているためである。

### 要件

- サイドバーの右端に、ドラッグできるリサイズ用のハンドルを追加する。
- Pointer Events APIを使う（ウィンドウのドラッグ／リサイズの実装と揃える）。
- サイドバーの幅には、使えなくなったりビューポート全体を覆ったりしないよう、妥当な最小値と最大値（例：150px〜600px）を設ける。
- リサイズ用のハンドルには、ホバー時とアクティブ時に分かる見た目の手がかり（`col-resize`へのカーソルの変更、控えめなハイライトなど）を付ける。
- サイドバーをリサイズしたら、メインのコンテンツ領域もそれに合わせて調整する。

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Notes: SPECはサイドバーのサイズ変更を必須としている（9.1節で❌と記され、唯一残っている未実装の項目である）。コードベースには、`PreviewWindow.prototype.setupResize`（`app.js`の419〜445行目）に、`pointerdown`／`setPointerCapture`／`pointermove`／`pointerup`を使う動作済みのPointer Eventsのドラッグ／リサイズのパターンがあり、これを水平方向のみのリサイズにそのまま応用できる。実装には3つのファイルが必要である。**`frontend/index.html`**：`#container`の内側の、`<div id="sidebar">`の後（またはその最後の子として）に`<div id="sidebar-resize-handle"></div>`を追加する。**`frontend/css/style.css`**：ハンドルをスタイルする（サイドバーの右端への絶対配置、`width: 4〜6px`、`cursor: col-resize`、ホバー時とアクティブ時のハイライト）。既存の`#sidebar`はすでに`flex-shrink: 0`と固定の`width: 300px`を持つため、リサイズは`sidebar.style.width`を更新するだけでよい。**`frontend/js/app.js`**：同じpointer captureのパターンを使い、（`PreviewWindow.prototype`ではなく）独立した`setupSidebarResize()`関数を追加する。幅は`Math.max`と`Math.min`で150px〜600pxに制限する。DOMContentLoadedで呼び出す。実装後に、SPEC.mdの9.1節を更新してこの項目を✅にしてもよい。設計上の曖昧さはなく、動作はすべて定められている。（2026-04-18時点のトリアージ）

## Resolution

`index.html`の、サイドバーとメイン領域の間にサイドバーのリサイズ用ハンドル（`#sidebar-resize-handle`）を追加した。幅5pxのドラッグできるバーとしてスタイルし、`col-resize`のカーソルと、ホバー時とアクティブ時の青いハイライトを付けた。`app.js`のDOMContentLoadedハンドラに、Pointer Eventsによる水平方向のリサイズ処理を追加し、150px〜600pxに制限した。SPEC.mdの9.1節を更新し、サイドバーのサイズ変更を実装済みとした。
