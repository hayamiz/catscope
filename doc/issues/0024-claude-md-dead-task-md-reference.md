---
title: CLAUDE.mdが存在しないTASK.mdを参照している
type: docs
priority: high
status: open
created: 2026-04-18
updated: 2026-04-18
---

## Description

CLAUDE.mdは`TASK.md`を2か所で参照している。

- 9〜11行目：「Implementation tasks are tracked in TASK.md」
- 64行目：プロジェクト構成のツリーに`TASK.md`が載っている

しかし`TASK.md`というファイルはリポジトリに存在しない。これは無効な参照であり、利用者を混乱させる。

### 背景

2026-04-18のgardenerによる監査で発見した。TASK.mdは開発の初期に使われていたが、その後削除され、CLAUDE.md内の参照だけが整理されずに残ったと思われる。
