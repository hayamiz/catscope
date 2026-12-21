---
title: README.mdのオプション表に--quiet/-qフラグが載っていない
type: docs
priority: medium
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

`--quiet` / `-q`フラグは`main.go:35`で実装され、SPEC.mdにも記載されているが、README.mdのオプション表には載っていない。READMEを読むユーザーはこのオプションの存在を知ることができない。

### 背景

2026-04-18のgardenerによる監査で発見した。このフラグは起動時のバナーを抑止するもので、READMEのオプション表が最後に更新された後に追加された。
