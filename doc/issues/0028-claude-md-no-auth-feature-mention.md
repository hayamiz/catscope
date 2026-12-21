---
title: CLAUDE.mdに認証機能への言及がない
type: docs
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

認証は`auth.go`で実装され、SPEC.md（4.2節）にも詳しく記載されている重要な機能だが、CLAUDE.mdには一切言及がない。Key Design Decisionsの節は、パスのセキュリティ、SVG／EPSの扱い、WebSocket、フロントエンドの制約を扱っているが、認証は扱っていない。

CLAUDE.mdを読んだ開発者は、認証が存在することも、その仕組みも知ることができない。

### 背景

2026-04-18のgardenerによる監査で発見した。認証は、最初のCLAUDE.mdが書かれた後に追加された。
