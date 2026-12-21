---
title: XMLファイルのプレビューでタグが消え、テキストだけが表示される
type: bug
priority: high
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

XMLファイル（例：`examples/text/sample.xml`）を既定の生表示（pretty-printオフ）でプレビューすると、テキストの中身だけが表示され、XMLのタグ（`<rss>`、`<channel>`、`<item>`など）がすべて消える。期待する動作は、XMLのソースをタグも含めてそのまま表示することである。

**注記**：当初の説明ではpretty-printモードの問題としていたが、これは誤りだった。問題は**生表示モード**（pretty-printオフ）で起きており、このときXMLファイルは`/preview/`エンドポイントから配信される。

### 再現手順

1. catscopeで`examples/text/sample.xml`を開く。
2. pretty-printモードがオフ（生表示）であることを確かめる。
3. テキストの中身（例：「Catscope Release Notes」「Latest releases and updates...」）だけが表示され、XMLのマークアップがすべて消えていることを確認する。

**期待する動作**：テキストエディタで開いたときと同じく、XMLのソースがすべてのタグを含めてプレーンテキストとして表示される。

**実際の動作**：XMLのタグが表示されない。ブラウザがタグを文字として表示せず、HTML/XMLの要素として解釈しているように見える。

### 背景

根本原因は、`/preview/`エンドポイントがXMLファイルを配信する方法にある。`mimetype.go`では`.xml`ファイルが`application/xml`に対応づけられている（25行目）。ブラウザはiframe内で`application/xml`を受け取ると、内容をXML文書として解析して描画するため、ブラウザによってはツリー表示になるか、タグがすべて取り除かれる。

### 関係するファイル

- `mimetype.go` — `.xml`のMIMEタイプの対応づけ
- `server.go` — `/preview/`ハンドラ（Content-Typeを上書きする方式の場合）

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 2 (mimetype.go, mimetype_test.go)
- Fix strategy: in-place
- Notes: `.xml`ファイルが`/preview/`から`application/xml`として配信されるため、ブラウザが生のテキストとして表示せずXML文書として解析している。他のテキストファイルと同じく、プレビューでは`.xml`を`text/plain; charset=utf-8`で配信すればよい。生表示はソースのテキストを表示するものなので、直し方に曖昧さはない。以前の修正（`/render/`への`nosniff`ヘッダの追加）はpretty-printモードに対するもので、引き続き有効である。（2026-04-18時点のトリアージ）

## Implementation Notes

### 修正方針

`/preview/`エンドポイントでXMLファイルを配信するとき、Content-Typeを`application/xml`でなく`text/plain; charset=utf-8`にする。これにより、ブラウザは他のテキストファイルと同じく、空白を保ったままソースをそのまま表示する。方法は次のどちらかである。

1. `mimetype.go`のテキスト用MIMEタイプの一覧に`.xml`を加える（最も簡単）
2. `/preview/`ハンドラで、XMLファイルに限ってContent-Typeを上書きする

### 以前の調査（pretty-printモード）

以前の修正で`/render/`エンドポイントに`X-Content-Type-Options: nosniff`を付けた。これはpretty-printモードの経路に対する修正で、現在も有効だが、生表示モードで起きる今回の問題は解決しない。
