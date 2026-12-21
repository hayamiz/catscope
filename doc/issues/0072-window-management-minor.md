---
title: ウィンドウをドラッグでタイトルバーが届かない位置に動かせ、内容のクリックで前面に出ない
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ウィンドウ管理（`frontend/js/app.js`、`frontend/css/style.css`）。

### 問題

1. ドラッグの位置が`#main`の内側に制限されていない（`app.js`の558〜561行目。`#main { overflow: hidden }`は`style.css`の169〜172行目）。タイトルバーを画面の端より上や左へドラッグすると（ポインタキャプチャがビューポートの外でもドラッグを続ける）、タイトルバーが隠れ、ウィンドウを移動も閉じもできなくなる。「Tile」か「Close all」でしか戻せない。
2. ドラッグ、リサイズ、サイドバーのハンドル（`app.js`の562〜568、590〜596、2296〜2303行目）は、`pointercancel`/`lostpointercapture`を処理しない。キャンセルされたドラッグがmove/upのリスナを付けたまま残し、次のドラッグでもう1組が追加される（コードからの判断。再現はしていない）。
3. ウィンドウの内容をクリックしても、前面に出ない。`pointerdown`のリスナがウィンドウ要素にある（`app.js`の321〜324行目）が、iframe内のポインタイベントは親のドキュメントに届かない。内容がiframeのウィンドウ（テキスト、描画、PDFのプレビュー。ほとんどのウィンドウ）が対象で、SPEC.mdの559行目と841行目は「ウィンドウをクリックすると前面に出る」としている。

### 再現と根拠

再現済み（フロントエンド担当、Chromium）。

- 1：上と左へドラッグしたあと、スタイルは`left:-250px; top:-250px`、タイトルバーの矩形は`[57,-206,653,-176]`、`#main`は`[305,42,1200,800]`で、`titlebarVisible:false`。
- 3：クリック前のz値は`one.txt=100, two.txt=101`。`one.txt`のiframe内をクリックしても変わらず、タイトルバーをクリックすると`one.txt=101, two.txt=100`になった。e2eの「should bring window to front on click」はタイトルバーしかクリックしないため、検出できない。
- 2はコードの読み取りのみ。

### 影響

ウィンドウが操作できなくなり、閉じることもできなくなる。前面に出ない問題は、SPECに書かれた動作と異なる。

### 直し方の案

- ドラッグの位置を、`top >= 0`で、かつタイトルバーの少なくとも約40pxが`#main`の中（横方向と縦方向）に残るように制限する。`setupDrag`、`setupResize`、サイドバーのハンドルで`pointercancel`/`lostpointercapture`を処理する。
- iframeの`onload`で、同一オリジンの`iframe.contentDocument`に`pointerdown`のリスナを付けて`bringToFront`を呼ぶ。PDFは、前面でないウィンドウの上に透明なオーバーレイを置くか、`window`の`blur`と`document.activeElement`の検出を使う。
- 内容のクリックで前面に出ることを検査するe2eテストに直す（#0069）。

### 関連

- 関連ファイル：`frontend/js/app.js`、`frontend/css/style.css`、`doc/SPEC.md`
- 関連チケット：#0069（e2eテスト）、#0018（タイトルバーのボタン）
- 所見の記録：frontbuild-5、frontbuild-6。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
