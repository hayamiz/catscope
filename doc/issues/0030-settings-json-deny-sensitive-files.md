---
title: .claude/settings.jsonに機密ファイル向けのdenyルールを追加する
type: chore
priority: high
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

`.claude/settings.json`は現在、`allow`リストが空で、`deny`ルールもない。Claude Codeが次のような機密ファイルを読み書きしないよう、明示的なdenyルールを追加する。

- `.env*` — 秘密情報を含む環境変数ファイル
- `*.pem`、`*.key` — 秘密鍵
- `credentials.json`、`secrets.json` — 認証情報の保管ファイル
- `**/id_rsa`、`**/id_ed25519` — SSHの秘密鍵
- `**/.aws/credentials` — AWSの認証情報

これは、将来そうしたファイルがプロジェクトのディレクトリに置かれた場合でも、Claude Codeの操作を通じて秘密情報が誤って露出することを防ぐ安全策になる。

### 背景

2026-04-18のgardenerによる監査で特定した。現在の`.claude/settings.json`にはdenyルールが設定されていない。denyルールの追加は、`.gitignore`による保護を補完する多層防御の措置である。
