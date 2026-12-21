---
title: タイトルバーの閉じるボタンの間隔と見た目を改善する
type: enhancement
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

ファイルウィンドウのタイトルバーのボタンに、関連する2つのUX上の問題がある。

### 1. アクションボタンと閉じるボタンの間隔が足りない

コピーボタン、pretty-printのトグルボタン、閉じるボタンがタイトルバーの中で密に並んでいる。そのため、コピーやトグルを押すつもりで、誤って閉じるボタンを押しやすい。閉じるボタンと他のアクションボタンの間に、ボタン1つ分ほどの余白を設ける。

### 2. 閉じるボタンが小さく、クリックできる範囲が分かりにくい

ウィンドウごとの閉じるボタン（`app.js:265-268`の`closeBtn`）は、素の`.btn`クラスと小さなSVGアイコン（`close.svg`）を使っている。クリックできる範囲が視覚的に分かりにくく、狙いにくい。一方、#0004で導入されたワークスペース単位の「Close All」ボタンは`.header-btn`クラスを使っており、余白、border-radius、ホバー効果が定義された、より明確な見た目になっている。

ウィンドウごとの閉じるボタンも、ワークスペース単位のボタンが使う`.header-btn`クラスと同じ見た目にし、アプリケーション内の閉じる系のボタンがすべて一貫して、はっきりクリックできると分かる見た目になるようにする。

### 背景

タイトルバーのボタンは、`frontend/js/app.js`の`PreviewWindow.prototype.init`の230〜273行目付近で構築される。閉じるボタンはタイトルバーの最後に追加される。

```js
var closeBtn = document.createElement("button");
closeBtn.className = "btn";
closeBtn.title = "Close";
closeBtn.innerHTML = '<img src="/assets/icons/close.svg" alt="Close">';
```

`.header-btn`のスタイル（`frontend/css/style.css:125-143`で定義）は、余白、border-radius、不透明度のトランジション、ホバー効果を一貫して備える。ウィンドウごとの閉じるボタンにも同じ扱いを適用する。

### 必要な変更

1. **CSS**：タイトルバーの閉じるボタンに`margin-left`（ボタン1つ分ほど。例：`margin-left: 8px`など）を加え、隣のアクションボタンから視覚的に離す。
2. **CSS／JS**：閉じるボタンのクラスやスタイルを`.header-btn`の見た目（余白、border-radius、ホバー効果）に合わせる。または、両方が使える共通のスタイルを作る。
3. **影響を受けるファイル**：
   - `frontend/js/app.js` — `PreviewWindow.prototype.init`内の閉じるボタンのクラスとスタイル
   - `frontend/css/style.css` — タイトルバーのボタンのスタイル

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: yes
- Affected files: 2 (frontend/js/app.js, frontend/css/style.css)
- Fix strategy: worktree
- Notes: タイトルバーのボタン（コピー、レンダリングのトグル、閉じる）はいずれもクラス`btn`で、サイズは20x20px、左マージンは4pxである。間隔の修正（閉じるボタンの`margin-left`を増やす）は機械的に行える（機械的な修正は一部のみ）。ただし、`.header-btn`のスタイルに合わせる提案には、軽微な設計上の問いがある。目立たせるために閉じるボタンを大きく（例：25x25px）するか、20pxのまま見た目のスタイルを改善するかである（ユーザーの判断は軽微）。CSS／JSの変更は小さく、`app.js:266`で閉じるボタンに専用のクラスを加え、間隔とホバー効果のCSSルールを追加すればよい。（2026-04-18時点のトリアージ）
