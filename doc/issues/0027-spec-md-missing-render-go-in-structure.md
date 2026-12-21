---
title: SPEC.mdのディレクトリ構成にrender.goが載っていない
type: docs
priority: low
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

SPEC.mdの10.1節はプロジェクトのディレクトリ構成を列挙しているが、HTMLレンダリング、Markdown変換、シンタックスハイライトを担う`render.go`が含まれていない。

### 背景

2026-04-18のgardenerによる監査で発見した。このファイルは、SPEC.mdのディレクトリ構成の節が最後に更新された後に追加された。
