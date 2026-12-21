---
title: フォント変更が、すでに開いているウィンドウに反映されない
type: bug
priority: medium
status: resolved
created: 2026-04-18
updated: 2026-04-18
---

## Description

ヘッダーのドロップダウンでフォントを変更しても、すでに開いているファイルのプレビューウィンドウの表示フォントが更新されない。変更後に開いたウィンドウだけが新しいフォントを使う。フォントの選択は、開いているすべてのウィンドウに即座に反映されるべきである。

### 再現手順

1. catscopeでファイルを1つ以上開く。
2. ヘッダーのドロップダウンでフォントを変更する（例：「Fira Code」から「Ubuntu Mono」へ）。
3. 既存のウィンドウが、古いフォントのまま表示されていることを確認する。

**期待する動作**：開いているすべてのウィンドウに、新しいフォントの選択が即座に反映される。

**実際の動作**：新しく開いたウィンドウだけが、選択したフォントを使う。

### 背景

根本原因は`frontend/js/app.js`にある。`applyFont()`関数（74行目）は、メインのドキュメントにCSSカスタムプロパティ`--catscope-mono-font`を設定する。これでiframe以外の要素のテキストは更新される。しかし、pretty-printで描画した内容はiframe内に表示され、iframeのCSSは独立しているため、親ドキュメントのCSSカスタムプロパティを継承しない。

`injectFontIntoIframe()`関数（81行目）は、iframeのドキュメントに`@font-face`宣言と`font-family`規則を正しく注入する。しかし呼ばれるのはiframeの`onload`イベント（314行目、348行目）だけで、フォント選択が変わったときには再度呼ばれない。

### 関係するファイル

- `frontend/js/app.js` — `applyFont()`関数（74行目）とフォント変更のイベントハンドラ（816行目）

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Notes: 確認済み。`applyFont()`（74行目）はCSSカスタムプロパティを設定してlocalStorageに保存するが、既存のウィンドウを走査しない。`injectFontIntoIframe()`（81行目）はiframeの`onload`イベント（314行目、348行目）でしか呼ばれず、フォント変更時には呼ばれない。修正は、フォント変更ハンドラ（816〜818行目）で`WindowManager.windows`を走査し、各ウィンドウのiframeを探して`injectFontIntoIframe()`を呼ぶことである。必要な仕組みはすべて揃っており、`WindowManager.windows`は単純な配列で、各ウィンドウのDOMにもアクセスできる。`app.js`への新規コードは10行程度と見積もる。（2026-04-18時点のトリアージ）

## Implementation Notes

### 修正方針

フォントが変わったとき、`applyFont()`が開いているすべてのウィンドウ（`WindowManager.windows`）を走査し、iframeを持つウィンドウでは、そのiframeにフォントを再注入する。具体的には次のようにする。

1. `applyFont()`内で`WindowManager.windows`を走査する。
2. 各ウィンドウについてiframe要素を探し、そのiframeに対して`injectFontIntoIframe()`を呼ぶ（または、注入済みの`<style>`要素を置き換えるか更新する）。

## Resolution

`frontend/js/app.js`の2つの関数を変更して修正した。

1. **`applyFont()`**：CSSカスタムプロパティとlocalStorageを設定した後、`WindowManager.windows`を走査するようにした。開いている各ウィンドウについて、`contentEl`内のiframeがあれば探し、`injectFontIntoIframe()`を呼んでフォントを更新する。iframeを持たないウィンドウ（画像プレビューなど）は、`querySelector("iframe")`のnullチェックで安全に飛ばされる。

2. **`injectFontIntoIframe()`**：注入する`<style>`要素に固定の`id="catscope-font-style"`を付けるようにした。2回目以降の呼び出しでは、IDで既存のstyle要素を探し、新しい`<style>`要素を追加せずに`textContent`をその場で更新する。これにより、フォントを繰り返し変更してもstyle要素が累積しない。

テキストファイルを開き、フォントセレクタを変更して、iframe内に注入されたstyle要素が新しいフォントファミリーを反映していることを確かめるe2eテストを`e2e/tests/font-selector.spec.ts`に追加した。
