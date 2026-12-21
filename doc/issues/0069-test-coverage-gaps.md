---
title: テストの不足と、失敗し得ないテストを直す（ハンドラ、ウォッチャー、更新、変換、e2e）
type: test
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：Goのユニットテストとe2eテスト。`go test -race ./...`は通り、カバレッジは70.8%だが、この水準のテストでは、同じレビューで見つかった多くの不具合が検出できない。重大な問題はそれぞれのチケットで扱い、ここでは、テストの追加だけをまとめて扱う。

### 問題

#### 1. ハンドラのテストの不足（goquality-17）

- `handlePreview`にユニットテストが一つもない（カバレッジ32.4%。Hostの検査のリクエストが1件触れるだけ）。CLAUDE.mdは、すべてのハンドラに成功、403、404のテストを要求している。`handleSave`と`handleLsdir`には、`server_test.go`に403のテストがない（`lsdir`の403は`hostcheck_test.go`の329行目にある）。
- トラバーサルのテストが「403または404」を受け付ける（`server_test.go`の68行目、`render_test.go`の378行目）。チェックを外し、ファイルが存在しない場合でも通る（#0058）。
- `server_test.go`の`TestHandleLsdirEntryFields`は、デコードのエラーを無視し、エントリをループするので、空や不正な応答でも通る。
- `main()`のカバレッジは44.9%、`isImageFile`は0%。

#### 2. 更新と変換のテスト

- `updater_test.go`の`TestSelfUpdateDownloadAndReplace`と`TestSelfUpdateHTTPError`は、`selfUpdate`を呼ばず、テストの中で手順を繰り返し、`httptest`自体を確かめている。`selfUpdate`と`getNewVersion`のカバレッジは0%（`releaseURL`が定数で、テストサーバを指せない）（http-6。詳細は#0056）。
- `converter_test.go`：`TestHasImageMagick`は何も表明せず、`TestPixelThreshold`は定数を自分自身と比較し、`TestConvertEPSToPNG_NoImageMagick`はImageMagickがある環境では飛ばされる。`getImageDimensions`と`convertEPSToPNG`は0%。

#### 3. ウォッチャーのテスト（watcher-12、goquality-17）

- `broadcast`、`broadcastDir`、`addDirWatch`、`removeDirWatch`が0%、`handleWebSocket`が28.3%。Goのテストは、接続上で`watch`/`unwatch`/`watch_dir`/`unwatch_dir`のメッセージを一度も送らず、`dir_changed`の受信も検査しない。
- 次の事例も扱っていない：2接続での監視の共有、重複した監視、監視していない`unwatch`、ハンドラ経由の切断時の後始末、不正なJSON、未知の型、32768バイトを超えるメッセージ、TOP_DIRの外へのwatch要求やシンボリックリンク経由、パスワードモードでcookieなしの`/ws`、ディレクトリの削除と作り直し。
- `TestWatcherHub_UnregisterClient`は`wsClient`を手で作るため、集合とカウントの不一致（#0062）を見られない。`TestWatcherHub_FileModification`は200msスリープするだけ（#0033に記載済み）。#0062〜#0065の不具合は、既存のテストではどれも検出されない。
- 再現用のヘルパ（`rvServer`、`rvDial`、`rvSend`、`rvRecv`、`rvState`）が、`/tmp/claude-326/s/306250394864/scratchpad/fullreview/work-watcher/review_watcher_test.go`にあり、`httptest`と`websocket.Dial`で、こうした事例が安く書けることを示している。

#### 4. セキュリティヘッダとスクリプト実行のテスト（xss-8）

- XSSのテストは`render_test.go`の36〜47行目にある、Markdown 1件に`<script>`が含まれないことを確かめる文字列の検査だけである。`server_test.go`は`/file/`や`/preview/`のヘッダを表明しない。プレビューした`.html`/`.svg`/`.xml`がスクリプトを実行しないことも、検査されない（#0042、#0043）。
- 名前の双方向制御文字をそのまま表示している：`rtl\u202Egnp.html`は`rtllmth.png`と表示され、実行可能な`.html`が画像に見える（`frontend/js/app.js`の272、786、805行目）。

#### 5. e2eテスト（frontbuild-11、frontbuild-12）

- (a) `e2e/tests/websocket.spec.ts`の41〜43行目は`expect(newSrc).toBeTruthy()`で終わるが、これは再読み込みがなくても成り立つ（#0033が修正の際に述べている）。ライブ更新のカバレッジをCLAUDE.mdが要求するのに、テストは緑になる。
- (b) PDFの固定ファイルとプレビューのテスト、EPSのテスト（501の経路）がない。CLAUDE.mdはPDFのプレビューを必須としている。
- (c) クリップボードのテストは、`hello.txt`ではトーストしか確認せず、クリップボードを読まない。`waitForTimeout(500)`に頼っており、取得が遅いとクリックが無言で何も起こさない。
- (d) 実際のログインページでのログイン・ログアウトのテストがない（#0051）。(e) z順のテスト（`window-management.spec.ts`の64〜66行目）はタイトルバーしかクリックしない（#0072）。(f) 特殊文字の名前（#0044）、ドラッグの限界のテストがない。
- (g) e2eのテストが、並列のワーカーで共有される、追跡対象の`e2e/testdata`を変更している。`websocket.spec.ts`の30〜39行目が`hello.txt`を書き換え、`directory-browsing.spec.ts`の54〜260行目が`testdata`と`testdata/subdir`にファイルを作る・消す。`hello.txt`の復元に`try/finally`がなく、タイムアウトやCtrl-Cが間に入ると、追跡対象のファイルが変更されたまま残る。既定のテスト用ポートは、catscope自体の既定の4567（`playwright.config.ts`の10、22行目）で、開発者のcatscopeが動いていると起動できない（`reuseExistingServer:false`のため、間違ったサーバをテストするよりは良い）。固定の待ち（`waitForTimeout`）が20か所ある（window-management 4、workspace-actions 5、upload 6、websocket 2、unknown-extension 2、clipboard 1）。

### 再現と根拠

- 1〜3は、カバレッジの出力と読み取り（confirmed）。`go test -race ./...`は通る。
- 5(g)は、並列のワーカーで3回実行して失敗は観測されなかった（88件、`--repeat-each=2`で176件が成功、264回の実行で不安定な失敗なし）ため、重要度は低く、コードの読み取りに基づく。
- 5の他の項目は、読み取りで確認（(a)は、#0033が壊れているのにスイートが緑であることから）。

### 影響

退行と上記の不具合がテストを通過する。特に、出荷済みの2つの不具合（#0033、#0051）が、テストに隠されていた。#0033の修正は、安全網のない状態でこのコードを書き直すことになる。

### 直し方の案

- ハンドラごとの表形式のテストで、厳密なステータスコードを表明する。`releaseURL`と実行ファイルのパスを`selfUpdate`の引数にし、`convert`/`identify`の実行を注入できるようにする。
- ウォッチャーは、`httptest`と実際の接続による、ハンドラ単位のテストを加え、手順ごと、および接続を閉じた後に、受信したメッセージとハブの状態（`refCounts`、`fsWatcher.WatchList()`）を表明する。
- Goのテストで、エンドポイントごとにCSP/`nosniff`を表明する。Playwrightで、スクリプトを持つファイルを開き、マーカーが設定されないことを表明する。名前の制御文字・双方向文字は、見える形のエスケープで表示する。
- e2e：`expect.poll`で、iframeの`src`のタイムスタンプが変わり、内容が新しいテキストになることを表明する。`test.pdf`とEPSの事例を加える。`navigator.clipboard.readText()`で読む。実際のログイン・ログアウトのテストを加える。`testdata`は実行ごとに一時ディレクトリにコピーして使い（アップロード用サーバと同様）、既定のポートをcatscopeの既定でない値にし、固定の待ちを`expect(...).toHaveCount`や`expect.poll`に置き換える。

### 関連

- 関連ファイル：`server_test.go`、`render_test.go`、`updater_test.go`、`converter_test.go`、`watcher_test.go`、`e2e/tests/*.ts`、`e2e/playwright.config.ts`
- 関連チケット：#0033、#0042、#0043、#0044、#0051、#0056、#0058、#0061、#0062〜#0065、#0072、#0014（過去のテストカバレッジ）
- 所見の記録：goquality-17、watcher-12、xss-8、frontbuild-11、frontbuild-12。upload-7とhttp-6のテストの不足は、それぞれ#0061、#0056に記載し、ここでは参照のみ。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/goquality.md`、`watcher.md`、`xss.md`、`frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
