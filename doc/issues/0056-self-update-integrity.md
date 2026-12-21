---
title: 自己更新とインストールスクリプトが完全性を検査せず、検証前にバイナリを置き換える
type: bug
priority: medium
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：`--system-update`（`updater.go`）、`scripts/install.sh`、`updater_test.go`。HTTP担当とGo品質担当が、それぞれ独立に指摘した。ネットワークでダウンロードして置き換えるため、実行はしておらず、すべてコードの読み取りによる。

### 問題

1. 完全性の検査がない：`updater.go`の14行目と38〜79行目は、github.comへのTLSだけを信頼し、チェックサム、署名、サイズ、ELFバイナリかどうかの検査がない。`http.Get`（38行目）は既定のクライアントでタイムアウトがなく、ダウンロードが止まると永遠に待つ。
2. 検証前の置き換え：ダウンロードしたバイナリを実行中のバイナリへ`os.Rename`（77行目）してから、はじめて`--version`を実行する（83行目）。その失敗も成功として報告される。バージョンの比較もなく、最新でも再取得し、ダウングレードもしてしまう。
3. アーキテクチャ：URLは`catscope-linux-amd64`に固定されている（14行目）。`install.sh`はarm64のビルドも入れるため、arm64上では動いているバイナリがamd64のバイナリに置き換えられる。Makefileの`build-release-linux`はamd64のみ。
4. メッセージ：`getNewVersion`（110〜117行目）は`--version`の出力全体（`Catscope vX.Y.Z`）を返すので、`Updated catscope to Catscope vX.Y.Z`と表示される。SPEC 12.3は`Updated catscope to v2.x.x`としている。
5. `scripts/install.sh`（31〜46行目、READMEの8行目は`curl ... install.sh | sh`でmasterブランチから取得）：`${INSTALL_DIR}/catscope`へcurlで直接書く（原子的でない）。ダウンロードが途中で切れると壊れたバイナリが残り、実行中のバイナリへの上書きは`Text file busy`で失敗する。`catscope-${OS}-arm64`やdarwin用の名前を提案するが、これらはビルドされない（404）。チェックサムも検証しない（公開もしていない）。
6. テスト：`updater_test.go`の43〜123行目の`TestSelfUpdateDownloadAndReplace`はダウンロード・chmod・renameをテストの中で再実装していて、本番コードを呼ばない。`TestSelfUpdateHTTPError`は、モックサーバの404が非200を返すことを確かめているだけである。`checkWritable`だけが実際にテストされている。`selfUpdate`と`getNewVersion`のカバレッジは0%（`releaseURL`が定数でテストサーバを指せない）。SPEC 11.9は自己更新の項目を検証済みとしている。ほかに`updater.go`の24〜26行目は`checkWritable`の実際のエラーを「permission denied」に置き換え（`%w`なし）、ENOSPCや読み取り専用ファイルシステムで誤った説明になる。

### 再現と根拠

コードの読み取りによる。一部、切り詰めは部分的に対策されている：`io.Copy`は`Content-Length`に満たないとエラーを返し、deferの後始末が一時ファイルを消す。

### 影響

- 前提条件：ユーザが`--system-update`またはインストーラを実行すること。
- リリースのアセットやアカウントが侵害されると、更新するすべてのユーザでコード実行になる。切り詰められた、または別アーキテクチャのダウンロードで、成功のメッセージのままインストールが壊れる。

### 直し方の案

- 各リリースに`SHA256SUMS`（できれば署名付き。minisignやcosignで、公開鍵をバイナリに埋め込む）を公開し、`rename`の前に検証する。
- アセットを`runtime.GOOS/GOARCH`から選ぶ。タイムアウト付きの`http.Client`を使う。ダウンロードした一時ファイルを`--version`で実行してから`rename`し、失敗なら中止する。バージョンが同じなら何もしない。「Catscope」の接頭辞を取り除く。
- `selfUpdate`を`updateBinary(exePath, url string, client *http.Client) error`のように分け、`httptest`で成功、404、切り詰めた本文、読み取り専用ディレクトリ、失敗時の一時ファイルの削除、モードの保持をテストする。
- `install.sh`は一時ファイルにダウンロードして検証し、`mv`する。非対応のOS/アーキテクチャは明確なメッセージで拒否する。

### 関連

- 関連ファイル：`updater.go`、`updater_test.go`、`scripts/install.sh`、`README.md`
- 関連チケット：#0057（依存の更新）、#0074（リリースビルド）、#0069（テストの不足）、#0009（インストール先の決定）
- 所見の記録：http-5、goquality-16、http-6。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`と`goquality.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
