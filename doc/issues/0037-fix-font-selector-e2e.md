---
title: 開いているプレビューへのフォントの反映を確かめるe2eテストが常に失敗する
type: test
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

e2eの`tests/font-selector.spec.ts:45`（`font change applies to already-open preview windows`）が、毎回30秒のタイムアウトで失敗する。master（#0031と#0032を取り込む前の7d04681を含む）でも失敗し、ほかのe2eはすべて通る。e2eが常に1件失敗するので、新しい失敗が紛れて見逃されやすい。

### 原因

テストの誤りで、アプリは正しく動いている（2026-12-21の調査）。

- 60〜63行目は、`iframe.elementHandle()`で取った`<iframe>`要素に対して`waitForSelector("#catscope-font-style")`を呼んでいる。`ElementHandle.waitForSelector`はその要素の子孫を探し、iframeの中の文書（`contentDocument`）は探さない。`<iframe>`要素には子孫が無いので、見つからずにタイムアウトする。
- アプリは`frontend/js/app.js`の`injectFontIntoIframe`（92〜104行目）で、iframeの文書の`<head>`に`<style id="catscope-font-style">`を足す。呼び出すのは、iframeの`onload`と、フォントを変えたときの`applyFont`である。調査では、プレビューを開いた直後に`contentDocument`からこの要素が見つかった。
- 同じテストの66行目以降は`iframe.evaluate(el => el.contentDocument...)`でiframeの中を見ており、こちらは正しい。誤っているのは待つ所だけである。
- このテストは#0019のコミットcd51f18（2026-04-18）で、チケットとテストだけを足す形で入った。入った時から通っていなかった可能性が高い（当時の実行の記録は無い）。

### 調査で走らせたもの

- `CATSCOPE_TEST_PORT=4671 npx playwright test tests/font-selector.spec.ts`：4件成功、1件失敗（このテスト）。
- 下の案Aと案Bの待ち方を一時的なテストで試し、どちらも通った（試したテストは消した）。
- ポート4567で別のcatscopeが動いていると、e2eはサーバを起動できずに失敗する。そのときは`CATSCOPE_TEST_PORT`で別のポートを使う。

## Implementation Notes

### 解決方法の候補

- 案A（勧め）：待つ所を`page.waitForFunction`に変え、iframeの`contentDocument`に`#catscope-font-style`ができるまで待つ。
  ```ts
  await page.waitForFunction(() => {
    const f = document.querySelector(".preview-window iframe") as HTMLIFrameElement | null;
    return !!f?.contentDocument?.getElementById("catscope-font-style");
  });
  ```
  - 利点：後に続く`iframe.evaluate`と同じく`contentDocument`を直接見るので、書き方がそろう。変更は数行で済む。
  - 欠点：セレクタを、ページで実行する関数の中に書く。
- 案B：`await expect(page.frameLocator(".preview-window iframe").locator("#catscope-font-style")).toBeAttached();`
  - 利点：Playwrightの定石で、自動で待ち直す。
  - 欠点：後に続く`evaluate`と書き方が混ざる。
- 案C：既存の`iframe.evaluate`を`expect.poll`で包んで待つ。
  - 利点：既存の評価のコードを使い回せる。
  - 欠点：やや冗長になる。

### 確認

- `npx playwright test tests/font-selector.spec.ts`の5件が通る。
- e2eの全体が、失敗なしで通る。
