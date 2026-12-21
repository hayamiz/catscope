---
title: 同梱フォントのライセンスをまとめたTHIRD_PARTY_LICENSESファイルを作成する
type: chore
priority: medium
status: resolved
created: 2026-04-18
updated: 2026-04-18
---

## Description

リポジトリのルートに`THIRD_PARTY_LICENSES`ファイルを作成し、同梱フォントのライセンスを記載する。

1. **Fira Code**（Nikita Prokopov）：SIL Open Font License 1.1
2. **Ubuntu Mono**（Dalton Maag Ltd）：Ubuntu Font License 1.0
3. **Victor Mono**（Rune Bjornerås）：SIL Open Font License 1.1

ファイルには、各フォントのライセンス全文を、見分けやすい節見出しで区切って含める。

### 背景

#0005（コーディング用Webフォントの同梱）の作業中に判明した課題である。フォントファイルは同梱済みだが、ライセンス全文の出力がコンテンツフィルタリングのポリシーによってブロックされたため、ライセンスファイルを生成できなかった。手作業か別の方法で作成する必要がある。

### コンテンツフィルタの問題

AI（Claude）によるライセンス全文の生成は、コンテンツフィルタリングポリシーによりブロックされる。これは著作権保護されたテキストの逐語的再現を防ぐフィルタであり、OFLのように自由にコピー可能なライセンスでも誤検出が発生する。

サブエージェント経由でも直接Writeツールでも、ライセンス全文を含むファイル生成はブロックされた。一方、ファイル構造（ヘッダー・著者名・ライセンス名のみ）やプリアンブル1段落程度は生成可能だった。

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Notes: ライセンステキストのAI生成はコンテンツフィルタでブロックされるため、公式リポジトリからのダウンロードと加工という方針を採用した。bashツールだけで実現できる。（2026-04-18時点のトリアージ）

## Implementation Notes

### 採用した戦略：ダウンロード＋加工

ライセンステキストをAIに生成させるのではなく、次の手順で取得した。

1. 各フォントの公式リポジトリからライセンスファイルを`curl`でダウンロードする。
2. ヘッダー付きで`THIRD_PARTY_LICENSES`ファイルに`cat`で結合する。

ダウンロード元：

- **Fira Code**：`https://raw.githubusercontent.com/tonsky/FiraCode/master/LICENSE`
- **Ubuntu Mono**：`https://raw.githubusercontent.com/canonical/Ubuntu-fonts/main/LICENCE.txt`
- **Victor Mono**：`https://raw.githubusercontent.com/rubjo/victor-mono/master/LICENSE`

## Resolution

公式リポジトリから`curl`でライセンスファイルをダウンロードし、節見出し付きで`THIRD_PARTY_LICENSES`ファイル（309行）を作成した。3フォント分のライセンス全文（OFL 1.1が2件、Ubuntu Font License 1.0が1件）を含む。
