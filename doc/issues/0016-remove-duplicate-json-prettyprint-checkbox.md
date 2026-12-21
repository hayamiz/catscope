---
title: 重複するJSONのpretty-printチェックボックスを削除し、統一されたレンダリングのトグルに一本化する
type: enhancement
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

JSONファイルのプレビューには現在、pretty-printの制御が重複して2つある。

1. **旧**：#0003より前からあった、JSON専用の「pretty-print」チェックボックス。
2. **新**：#0003で導入された、統一された生表示／pretty-printのトグルボタン。`/render/`エンドポイントを通じて、JSONを含む複数のファイル形式のpretty-printを扱う。

この2つの制御は冗長で、ユーザーを混乱させるおそれがある。生表示とpretty-print表示の切り替えは、#0003のトグルボタンだけで行うべきであり、旧来のJSON専用pretty-printチェックボックスは削除する。

### 背景

#0003で、サーバー側の`/render/`エンドポイントと、ファイルウィンドウのタイトルバーのトグルボタンが導入された。これはJSON、Markdown、YAMLのpretty-printと、ソースコードのシンタックスハイライトに対応している。旧来のJSON専用チェックボックスはこの統一された方式より前のもので、現在は置き換えられている。両方の制御があると、UIが煩雑になり、状態が食い違う（例：チェックボックスは有効なのにトグルは生表示、またはその逆）おそれがある。

### 関係するファイル

- **フロントエンド**：`frontend/js/app.js` — JSONのpretty-print用チェックボックスの生成とイベント処理のロジック
- **フロントエンド**：`frontend/css/style.css` — 旧チェックボックス固有のスタイル
- **仕様**：`doc/SPEC.md` — 旧チェックボックスの動作に触れている可能性がある

## Triage

- Complexity: low
- Mechanical fix: no
- Requires user decision: yes
- Affected files: 0 (対象となる変更なし)
- Fix strategy: in-place
- Notes: 現在のコードベースに、JSON専用のpretty-printチェックボックスの重複は見つからなかった。#0003の統一されたレンダリングのトグルが、すでに生表示とpretty-print表示を切り替える唯一の手段になっている。`app.js`には、JSONのpretty-print用の`<input type="checkbox">`もチェックボックス関連のコードも存在しない。issueが言及する「旧」チェックボックスは存在せず、実装されたことがないか、すでに削除されたか、推測で書かれたものである。このissueはwontfix／invalidとしてクローズするか、報告者が見た重複する制御が何かを明確にしてもらう必要がある。機械的な修正としては「no」だが、これはissueが無効であるためである。（2026-04-18時点のトリアージ）
