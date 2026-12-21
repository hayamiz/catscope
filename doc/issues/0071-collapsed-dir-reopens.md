---
title: 折りたたんだディレクトリが、親の更新で勝手に再び開き、サーバ側の監視が漏れる
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ファイルツリー（`frontend/js/app.js`）。

### 問題

`collapseDir`（`app.js`の728〜734行目）は、折りたたんだディレクトリ自身の`DirWatcher`のエントリを削除し、自身の`unwatch_dir`だけを送る。展開されたままの子孫は、切り離された`<ul>`を指して`DirWatcher.dirs`に残り、サーバでも監視されたままになる。親を再び展開したあとの`dir_changed`で、`DirWatcher.refresh`（612〜627行目、接頭辞が一致するすべてのパスを集める）が、古い子孫を`expandedChildren`として渡すため、ユーザには折りたたまれて見える子孫が再び展開される。WebSocketの再接続時には、古いパスが再び監視され（653〜656行目）、その後の展開ごとに、解放されないサーバ側の参照が1つずつ増える。

### 再現と根拠

再現済み（フロントエンド担当、`probe1.js`）：`sub`を展開し、`sub/inner`を展開し、`sub`を折りたたむ。送られたフレームは`{"type":"unwatch_dir","path":"sub"}`だけ。`sub`を再展開すると`sub/inner`は折りたたまれている（`data-opened`がnull、`deep.txt`が0件）。`sub/trigger.txt`を作ると、`sub/inner`の`data-opened`が`true`になり、`deep.txt`が見える（1件）。

### 影響

ユーザの操作なしにツリーの状態が変わる。子孫を開いたままの親を折りたたむたびに、サーバの監視とクライアントのマップのエントリが漏れる。

### 直し方の案

- `collapseDir`で、パスと一致するか`path + "/"`で始まるすべての`DirWatcher`のキーを削除し、それぞれに`unwatch_dir`を送る。
- #0062（参照カウントの不一致）と#0063（ディレクトリの作り直し）の修正との整合を確認する。ツリーの折りたたみと再展開を検査するe2eテストを加える。

### 関連

- 関連ファイル：`frontend/js/app.js`
- 関連チケット：#0062、#0063、#0069
- 所見の記録：frontbuild-4。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
