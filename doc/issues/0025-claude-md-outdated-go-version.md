---
title: CLAUDE.mdはGo 1.22+と記すが、go.modはGo 1.25.0を要求している
type: docs
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

CLAUDE.mdの30行目は、技術スタックが「Go 1.22+」だと記しているが、`go.mod`では`go 1.25.0`が指定されている。文書上の最低バージョンが古く、誤解を招く。

### 背景

2026-04-18のgardenerによる監査で発見した。`go.mod`のGoのバージョンを上げた際に、CLAUDE.mdが更新されなかったと思われる。
