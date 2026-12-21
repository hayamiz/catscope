---
title: 開いているプレビューへのフォントの反映を確かめるe2eテストが常に失敗する
type: test
priority: medium
status: resolved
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

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 1 (e2e/tests/font-selector.spec.ts)
- Fix strategy: in-place
- Notes: 原因の記述は実際のコードと一致し、e2eテストの待ち方を数行直すだけで、アプリの変更は要らない。案A・B・Cはどれも結果が同じで、振る舞いや設計の違いは無いので、利用者の判断は要らない。勧めの案Aで進める。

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

### 調査メモ（トリアージ）

- 直す所は`e2e/tests/font-selector.spec.ts`の59〜63行目だけである。`applyFont`は、開いているiframeの`<style>`を同期的に更新するので（`frontend/js/app.js`の74〜90行目）、待ち方を直せば、66行目以降の確かめに競合は無い。
- 同じ誤りの書き方はほかに無い。`upload.spec.ts`の631〜632行目は`contentFrame()`の`waitForSelector`でiframeの文書の中を見ており、正しい。
- 案A・B・Cは結果が同じで、書き方の好みの違いだけである。案Aで進める。

### 確認

- `npx playwright test tests/font-selector.spec.ts`の5件が通る。
- e2eの全体が、失敗なしで通る。

## Resolution

`e2e/tests/font-selector.spec.ts`だけを直した。アプリは変更していない。

- 待つ所を、`iframe.elementHandle()`と`waitForSelector`から、案Aの`page.waitForFunction`（iframeの`contentDocument`に`#catscope-font-style`ができるまで待つ）に変えた。使わなくなった`iframeElement`変数は削除した。
- 修正後の実行で、同じテストにもう1つの誤りが見つかったので、同じファイルの中で直した。`updatedFont`と`finalFont`は、注入されたCSS全体の文字列で、全フォントの`@font-face`規則を含む。そのため`not.toContain("Fira Code")`と`not.toContain("Ubuntu Mono")`は、フォントが正しく切り替わっていても失敗した。ヘルパー`bodyFamily`で`body, pre`規則の`font-family`宣言だけを取り出し、そこで`toContain`と`not.toContain`を確かめるようにした。同じ理由で、初期のフォントの確かめ（`expect(initialFont).toContain("Fira Code")`）もどのフォントでも通っていたので、`bodyFamily`を通して確かめるようにした（この1行は親のエージェントが足し、単一テストの5件が通ることを確かめた）。
- 修正前の単一テスト（`CATSCOPE_TEST_PORT=4671 npx playwright test tests/font-selector.spec.ts`）：4件成功、1件失敗（このテストが30秒でタイムアウト）。
- 待ちだけを直した時点：待ちは通り、`not.toContain("Fira Code")`で失敗した（上記の2つ目の誤り）。
- 修正後の単一テスト：5件すべて成功。
- e2eの全体（`CATSCOPE_TEST_PORT=4671 npx playwright test`）：83件すべて成功、失敗0件。
