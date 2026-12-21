---
title: .gitignoreに機密ファイル向けの防御的なパターンが足りない
type: chore
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

現在の`.gitignore`には、一般的な機密ファイルの種類に対する多層防御のパターンが含まれていない。

- `.env*` — 環境変数ファイル
- `*.pem`、`*.key` — TLS／SSHの秘密鍵
- `credentials.json`、`secrets.json` — 認証情報のファイル

現時点でリポジトリにこうしたファイルは存在しないが、これらのパターンを加えておけば、将来の誤コミットを防げる。

### 背景

2026-04-18のgardenerによる監査で発見した。これは既存の漏えいへの対応ではなく、予防策である。
