---
title: CLAUDE.mdのプロジェクト構成にソースファイルが載っていない
type: docs
priority: high
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

CLAUDE.mdのプロジェクト構成のツリーに、リポジトリに存在する次のソースファイルが載っていない。

- `auth.go` — 認証（パスワード保護）
- `render.go` — HTMLレンダリング、Markdown、シンタックスハイライト
- `mimetype.go` — MIMEタイプの判定
- `updater.go` — 自己更新の仕組み

frontendの部分にも次が載っていない。

- `frontend/login.html` — 認証用のログインページ
- `frontend/fonts/` — Webフォントのディレクトリ（FiraCode、UbuntuMono、VictorMono）

### 背景

2026-04-18のgardenerによる監査で発見した。CLAUDE.mdの40〜66行目のプロジェクト構成のツリーは、これらのモジュールが追加される前に書かれたものである。CLAUDE.mdを読んだ開発者は、コードベースの全体像を不完全にしか把握できない。
