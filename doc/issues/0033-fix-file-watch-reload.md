---
title: 開いたファイルの変更でプレビューが自動で再読み込みされない
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

プレビューのウィンドウで開いたファイルが変更されても、ウィンドウの表示が自動で再読み込みされない。WebSocketのファイルの監視の鍵が、登録と照合で食い違っているため、`file_modified`、`file_renamed`、`file_deleted`のメッセージがクライアントに届かない。この形は最初の実装（dcfd72f）からで、`doc/SPEC.md`の11.6は「Preview auto-updates when a file is modified」を実装済みとしている。

### 見つけた経緯

#0031（ドラッグ＆ドロップによるアップロード）のトリアージで、決定5の「上書きしたファイルを開いているウィンドウは、既存の監視で更新される」という前提をコードと突き合わせて見つけた。#0031の決定25で、別のチケットにすると決めた。

### 原因

- `watch`を受けると、`watcher.go`の317〜321行目は、ファイルの親ディレクトリを監視する。そのとき、親ディレクトリのパスを鍵として、クライアントの`watched`と、`addWatch`（196〜203行目）の`pathToRel`に入れる。
- fsnotifyのイベントの`Name`は、変わったファイルのパスである。`handleFSEvent`（91行目）はそのパスで`pathToRel`を引くので見つからず、メッセージを作らない。
- 仮に見つかっても、`broadcast`（139行目）はファイルのパスでクライアントの`watched`を引くので、どのクライアントにも送らない。
- 鍵が親ディレクトリなので、同じディレクトリの2つのファイルを開くと`pathToRel`の値が後の方で上書きされる。また、片方の`unwatch`（323〜332行目）で、もう片方の監視も外れる。
- エディタの保存や`os.Rename`による置き換えでは、変わった名前に`Create`のイベントが出る。98〜105行目の分岐は`Write`、`Rename`、`Remove`しか扱わない。そのため、鍵を直しても、置き換えによる保存では更新されない。#0031のアップロードの上書きもこの形である。

### テストが見逃した理由

- `watcher_test.go`の`TestWatcherHub_FileModification`（55〜72行目）は、ファイルを書き換えてパニックしないことだけを確かめ、メッセージが送られたかを見ていない。
- `e2e/tests/websocket.spec.ts`の「should reload preview when file is modified」は、41〜42行目のコメントのとおり、再読み込みが起きたかを確かめていない。

### 要件

- プレビューのウィンドウで開いたファイルが変更されたら、`file_modified`を送り、ウィンドウを再読み込みする（`doc/SPEC.md`の287行目と408〜409行目のとおり）。
- 置き換えによる保存（`Create`のイベント）でも`file_modified`を送る。
- 同じディレクトリの複数のファイルを開いても、それぞれの監視と`unwatch`が互いに干渉しない。
- ディレクトリの監視（`watch_dir`と`dir_changed`）は今のまま動く。

### 関係するファイル

- `watcher.go`：`handleFSEvent`（84〜126行目）、`broadcast`（128行目）、`addWatch`と`removeWatch`（196〜219行目）、`watch`と`unwatch`の処理（311〜332行目）
- `watcher_test.go`：メッセージが送られることを確かめるテスト
- `e2e/tests/websocket.spec.ts`：再読み込みが起きたことを確かめる
- `doc/SPEC.md`：11.6

## Implementation Notes

- ファイルの監視は、fsnotifyでは親ディレクトリを監視したまま、鍵をファイルの絶対パスにする。ファイルごとの参照の数と`pathToRel`をファイルのパスで持ち、fsnotifyの親ディレクトリの監視は、そのディレクトリのファイルの監視とディレクトリの監視（`watch_dir`）を合わせた参照の数で付け外しする（今の`ensureFSWatch`と`maybeRemoveFSWatch`との関係を確かめる）。
- クライアントの`watched`もファイルの絶対パスを鍵にし、`unregisterClient`（252行目）での後始末も合わせて直す。
- 監視しているファイルへの`Create`は`file_modified`として扱う。`Rename`と`Remove`の直後に同じ名前の`Create`が来る置き換えの保存では、100msのデバウンスで最後の`file_modified`だけが送られるようにする（`file_deleted`を送ってからすぐ`file_modified`を送ると、画面がいったん削除の表示になる）。
- テストは、`watcher_test.go`で`httptest`のWebSocketか、`wsClient`を差し替えられる形にして、書き換え、置き換え、削除でそれぞれのメッセージが届くことと、同じディレクトリの2つのファイルの監視が干渉しないことを確かめる。e2eでは、ファイルを書き換えた後にプレビューの`src`のタイムスタンプが変わることを`expect.poll`で確かめる。
