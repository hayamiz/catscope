---
title: アップロードの細かな問題（一時ファイルのモード、名前の検査、fsync、プロトタイプ名の衝突判定）
type: bug
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ファイルのアップロード（`upload.go`、`frontend/js/app.js`）。シンボリックリンクの競合に関する重大な部分は#0060で扱い、ここでは影響の小さい4件をまとめる。

### 問題

#### 1. 上書き時の一時ファイルが既定のモードで作られる

`createUploadTemp`（`upload.go`の369〜383行目）は既定のモード（0666から`umask`を引いたもの。通常は0644）で一時ファイルを作る。置き換える対象のファイルの0600などのモードが適用されるのは、本文をすべて書き終えた後、`rename`の直前だけである（443〜450行目）。しかもそのモードは、本文を読む前の`Lstat`の結果から取っている。

#### 2. 名前に制御文字や不正なUTF-8が通る

`validateUploadName`（`upload.go`の120〜132行目）は、改行、ESCシーケンス、U+202E、UTF-8でないバイト列を拒否しない。`upload_test.go`の999〜1027行目にそのような事例がない。

#### 3. fsyncなしで`rename`する

一時ファイルを`Sync`せずに閉じて`rename`する（`upload.go`の423〜426行目、451行目）。上書きの直後にクラッシュすると、201を返した後でも、名前の下に切り詰められたファイルが残りうる。

#### 4. 同名の衝突判定が素のオブジェクトをマップとして使う

`frontend/js/app.js`の963〜965行目（`var map = {}`）と1038行目（`entries[item.name]`）で、`constructor`、`toString`、`__proto__`、`hasOwnProperty`、`valueOf`のような`Object.prototype`のプロパティ名のファイルが、継承された関数が真と評価されるため、常に衝突と判定される。

### 再現と根拠

- 1（再現済み）：`POST /api/upload/priv?name=key.pem&conflict=overwrite`の本文を止めている間に、`ls -la top2/priv`で`-rw-r--r-- ... .catscope-upload-ff81462b0ac392ea`と`-rw------- ... key.pem`が並び、`cat top2/priv/.catscope-upload-*`が新しい内容`NEW-SECRET-PART1`を表示した。
- 2（ファイルが作られることは再現済み。lsdirとUIへの影響は推測で未確認）：`?name=a%0ab%1b%5b31m.txt`、`?name=%ff%fe.txt`、`?name=%E2%80%AEtxt.exe`のそれぞれでファイルが作られた（`ls -la top | cat -A`で`a$ b^[[31m.txt`、`M-^?M-~.txt`、`M-bM-^@M-.txt.exe`）。
- 3は、クラッシュの影響は推測（確認していない）。
- 4（ロジックはnodeで再現済み。ブラウザでは未確認）：`a.txt`だけの一覧に対し、`constructor`、`toString`、`__proto__`、`hasOwnProperty`、`valueOf`がすべて`file`、`b.txt`は`null`になった。

### 影響

- 1：前提条件は`--allow-upload`、共有マシン、ほかのローカルユーザが入れるディレクトリで、より厳しいモードのファイルを上書きすること。アップロードの間、ほかのローカルユーザが`.catscope-upload-*`から新しい内容を読める。
- 2：JSONで表せない名前はUIで開けない・照合できない可能性が高い。改行やESCの名前は端末の一覧を乱し、U+202Eの名前は表示が紛らわしくなる。非ブラウザの認証済みクライアントが対象。
- 3：まれなクラッシュ時のデータの欠損。
- 4：該当する名前でUIが不正になり（Rename/Overwriteのダイアログが出る）、セキュリティ上の影響はない（最終的な判断はサーバが行う）。

### 直し方の案

- 1：一時ファイルを0600で作り、本文が完成してから記述子上で広げる（上書きでは置き換え対象のビット、新規では`0666 &^ umask`）。#0060の修正（記述子でのchmod）と一緒に行うのが自然。
- 2：`utf8.ValidString`を満たさない名前や`unicode.IsControl`の文字（必要ならbidi制御文字）を含む名前は、400 `invalid_name`で拒否する。テストの事例とSPEC 3.6の1行を加える。
- 3：`Close`の前に`tmp.Sync()`を呼ぶ。
- 4：`Object.create(null)`または`Map`を使い、`constructor`という名前のファイルのe2eの事例を足す。
- 上記に加えて、同じ名前への2件のHTTPアップロードを競合させるテスト（現在は`placeNoReplace`のみ）と、一時ファイルのモード、制御文字・不正なUTF-8の名前を扱うテストを足す（#0069）。

### 関連

- 関連ファイル：`upload.go`、`upload_test.go`、`frontend/js/app.js`
- 関連チケット：#0031（アップロード機能。ここで決定済みの事項は報告していない）、#0060、#0047、#0069
- 所見の記録：upload-3、upload-5、upload-6、upload-7。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/upload.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
