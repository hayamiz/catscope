---
title: リリースバイナリが動的リンクで、リリーススクリプトが作業ツリーを検査せずにタグを付ける
type: chore
priority: medium
status: resolved
created: 2026-12-21
updated: 2026-12-23
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：ビルドとリリース（`Makefile`、`scripts/create-release.sh`、`scripts/install.sh`）。ビルドは実際に行って確認し、スクリプトはコードの読み取りによる。

### 問題

1. 動的リンク：Linux/amd64のホストで`make build-release-linux`（`Makefile`の3行目、17〜21行目）を実行すると、CGOが有効なままビルドされる。`file`は「dynamically linked, interpreter /lib64/ld-linux-x86-64.so.2」と表示し、`ldd`は`libc.so.6`を示し、`CGO_ENABLED=1`である。バイナリはビルドホストのglibcのバージョンに依存し、muslのAlpineや古いディストリビューションでは動かない。それでもinstall.shは、あらゆるLinuxにこれを渡す。`-trimpath`もなく、バイナリの中にビルドホストのパスが11か所見つかった。
2. リリーススクリプト（`scripts/create-release.sh`の98〜103行目、181〜218行目）：クリーンな作業ツリー、ブランチ、テストとlintの合格のいずれも確認しない。バージョンの質問に「no」と答えると、`VERSION`を書き換え（`NEWS.md`も編集される）るがコミットせず、HEADにタグを付ける。つまりタグは、出荷されるバイナリと`VERSION`/`NEWS`が一致しないコミットを指す。
3. インストーラ（`scripts/install.sh`の31〜45行目）：`catscope-${OS}-arm64`とdarwinの名前を提示するが、これらはビルドされない（404になる）。最終のパスに直接ダウンロードする（転送に失敗すると壊れたバイナリが残り、実行中のcatscopeへの上書きは`ETXTBSY`になる）。チェックサムの検証もない（公開もしていない）。

### 再現と根拠

- 1はビルドして確認（`file`、`ldd`、`CGO_ENABLED=1`）。
- 2と3はコードの読み取り（likely）。

### 影響

起動しないシステムがあるリリース、再現できないタグ、壊れやすいアップグレード。

### 直し方の案

- `CGO_ENABLED=0 go build -trimpath ...`でビルドする。
- リリーススクリプトで`git diff --quiet`を要求し、`make lint test`を実行し、タグの前に`VERSION`/`NEWS`をコミットする。
- `SHA256SUMS`を公開する。`install.sh`は一時ファイルにダウンロードして検証し、`mv`する。対応しないOS/アーキテクチャは、はっきりしたメッセージで拒否する。

### 関連

- 関連ファイル：`Makefile`、`scripts/create-release.sh`、`scripts/install.sh`
- 関連チケット：#0056（自己更新とインストーラの完全性）、#0057（`toolchain`行、govulncheck）、#0009（インストール先）
- 所見の記録：frontbuild-14。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）

## Triage

- Complexity: medium
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 5-7 (Makefile, scripts/create-release.sh, scripts/install.sh, DEVELOPMENT.md, README.md, doc/SPEC.md)
- Fix strategy: worktree
- Notes: 動的リンクはcgoを使っていないため`CGO_ENABLED=0 -trimpath`で機械的に直る。リリーススクリプトとインストーラは、未ビルドのarm64/darwinの扱い、`SHA256SUMS`の公開、VERSIONの編集経路、事前検査の範囲に挙動の異なる選択肢がある。どれにも推奨の既定値があり、それを採れば判断を待たずに進められる。

## Implementation Notes

### 調査結果

- cgoは不要。`import "C"`、`os/user`、`net.Lookup*`、`plugin`はいずれも使っていない（標準の`net/http`のみ）。そのため`CGO_ENABLED=0`でビルドしても挙動は変わらない。名前解決は純Goのリゾルバになる。
- `updater.go`の`releaseURL`は`catscope-linux-amd64`に固定されている。`--system-update`は`/proc/<PID>/exe`を使うのでLinux専用。アセット名を変えないかぎりupdaterは変更不要。
- `scripts/install.sh`は`uname -m`のaarch64をarm64に直し、OSも`uname -s`から取るため、`catscope-darwin-*`と`catscope-linux-arm64`を要求するが、`Makefile`はlinux/amd64しかビルドしない。
- `scripts/create-release.sh`は検査がなく、「no」の分岐で`VERSION`を書き換えるがコミットしない。タグはHEADに付く。
- シェルスクリプトのテストはない。shellcheckは本環境では未導入。

### 実装方針

1. `Makefile`
   - `build-release-linux`を`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY)-linux-amd64 .`にする。
   - `build-release`にも`-trimpath`と`CGO_ENABLED=0`を付ける。
2. `scripts/create-release.sh`（Phase 1に追加）
   - `git status --porcelain`が空であること（未コミットの変更と追跡していないファイルがないこと）を要求する。`releases/`は.gitignore済み。
   - 現在のブランチが`master`であることを確認する。
   - upstreamとHEADが一致していることを確認する。
   - `make lint test`を実行し、失敗したら中止する（e2eは任意）。
   - 「VERSIONは正しいか」に「no」と答えた場合は、VERSIONの書き換えをやめ、「VERSIONとNEWS.mdを編集してコミットしてから再実行する」と案内して終了する。
   - ビルド後に、静的リンクの確認（`file`に"statically linked"が含まれる、または`ldd`が"not a dynamic executable"）を入れる。
   - `sha256sum`（なければ`shasum -a 256`）で`SHA256SUMS`を作り、`releases/v${VERSION}/`に置き、`gh release create`のアセットに加える。
3. `scripts/install.sh`
   - OSとarchを検査し、`linux`かつ`amd64`（x86_64）以外は、対応していない旨と、ソースからのビルド方法を示して終了する。
   - `mktemp`で一時ファイル（インストール先と同じディレクトリ）にダウンロードし、`trap`で後始末する。
   - `SHA256SUMS`を取得して一致を確認し（sha256sumもshasumもない場合は警告のうえスキップ）、`chmod +x`してから`mv -f`で置き換える（実行中のバイナリへの上書きによる`ETXTBSY`を避ける）。
4. ドキュメント：DEVELOPMENT.mdの「Creating a Release」の手順、README.mdとdoc/SPEC.mdの12.2節の対応プラットフォーム（linux/amd64のみ）と検証の記述を更新する。

### 代替案とトレードオフ

- arm64/darwinを公開する案は、ビルドの追加だけでなく`updater.go`の変更が必要になり、実機検証もできないので今回は見送る（別チケットを推奨）。
- スクリプトがVERSIONを自動でコミットする案は、NEWS.mdの編集を含む変更をスクリプトが勝手にコミットすることになり、クリーンな作業ツリーの検査とも競合するので採らない。
- e2eを必須にする案は、Playwrightとブラウザがない環境で`make release`が失敗するので採らない。
- `SHA256SUMS`は同じGitHubのリリースに置くので、リリースを差し替えられる攻撃者には効かない。破損の検出が主な効果で、署名は#0056の領域になる。

### 決めること

1. 未ビルドのarm64/darwin：install.shで拒否する（推奨。`--system-update`がLinux専用でアセット名も変わらない）か、ビルドして公開するか。
2. `SHA256SUMS`：公開し、検証ツールがある場合だけ検証する（推奨。リリース側の変更が小さく、ツールのないマシンを壊さない）か、今回は見送るか。ツールがない場合に失敗させるか。
3. VERSIONの編集：拒否して案内する（推奨。コミットの範囲が明確になり、クリーンな作業ツリーの検査と整合する）か、スクリプトでコミットするか。
4. 事前検査：`master`と`make lint test`を必須にし、e2eは任意にする（推奨。e2eはPlaywrightのブラウザが要り、リリース用のマシンにあるとは限らない）か、e2eも必須にするか。

### 決定事項（2026-12-23の聞き取り）

すべて推奨の既定値とした。

1. arm64とdarwin：install.shで、linux/amd64以外をはっきりしたメッセージで拒否する。ビルドと公開は別チケットに切り出す。
2. `SHA256SUMS`：リリースのアセットとして公開し、install.shは`sha256sum`か`shasum`があれば検証する。どちらもなければ警告して検証を省く。
3. VERSIONの編集：リリーススクリプトはVERSIONを書き換えない。「no」と答えたら、VERSIONとNEWS.mdを編集してコミットしてから再実行するよう案内して終了する。
4. 事前検査：クリーンな作業ツリー、ブランチが`master`であること、upstreamとの一致、`make lint test`の合格を必須にする。e2eは任意にする。

### 最小のリリース前範囲

v2.5.0の前に必須なのは、`Makefile`の静的リンクと`-trimpath`、create-release.shの事前検査（クリーンな作業ツリー、ブランチ、`make lint test`、VERSIONの書き換えの廃止）、install.shの未対応OS/archの拒否と一時ファイル経由の置き換えである。`SHA256SUMS`は決めること2の結論しだい。arm64/darwinのビルドと公開は別チケットに切り出す。CLAUDE.mdの「Branch: catscope-dev-v2」はリポジトリの実態（`master`）と食い違うが、このチケットの範囲外とする。

### 検証手順

- `bash -n scripts/create-release.sh`と`sh -n scripts/install.sh`で構文を確認する（shellcheckが入手できれば実行する）。
- `make build-release-linux`の後に、`file catscope-linux-amd64`が"statically linked"を示し、`ldd`が"not a dynamic executable"を返すことを確認する。`strings`でビルドホストのパスが残っていないことも確認する。
- `make lint test`を実行する。
- create-release.shは、作業ツリーが汚れた状態、`master`以外のブランチ、VERSIONの「no」の分岐で、それぞれ中止されることを確認する。実際のタグ付けや`gh release create`は実行しない。
- install.shは、`CATSCOPE_INSTALL_DIR`を一時ディレクトリにして実行し、未対応のアーキテクチャ（`uname`をスタブ化）が拒否されること、ダウンロードの失敗時に既存のバイナリが残ることを確認する。実際のダウンロードは、v2.5.0の公開後に確認する。

## Resolution

ブランチ`ticket/0074-release-build-hygiene`のコミットa602287、aff8d8c、053cfa5、581996aで実装した（7ファイル、181行の追加と37行の削除）。

- `Makefile`：`build-release`と`build-release-linux`を`CGO_ENABLED=0`と`-trimpath`付きにした。`.PHONY`とほかのターゲットは変えていない。
- `scripts/create-release.sh`：
  - 最初に、作業ツリーがクリーン（`git status --porcelain`が空で、追跡していないファイルも無い）、ブランチが`master`、`git fetch`の後のHEADが`@{upstream}`と一致、の3つを求め、`make lint test`を実行する。どれかを満たさなければ中止する。e2eは任意とし、DEVELOPMENT.mdに手順を書いた。
  - `go version`を表示し、`https://go.dev/dl/?mode=json`から同じマイナー版の最新のパッチ版を求める（grep、sed、`sort -V`。rcとbetaは除く）。ローカルが古ければ警告して`GOTOOLCHAIN=go1.X.Y make release`を案内し、続けるかを尋ねる。取得できないときは、ローカルの版で続けてよいかを尋ねる。どちらも既定はno。
  - 「VERSIONは正しいか」にnoと答えると、VERSIONを書き換えず、VERSIONとNEWS.mdを編集してコミットとpushをしてから再実行するよう案内して、終了コード1で終わる。
  - ビルドの後に静的リンクを確かめ（`file`の"statically linked"か、`ldd`の"not a dynamic executable"）、満たさなければ中止する。
  - `SHA256SUMS`（`<hash>  catscope-linux-amd64`の形）を作り、バイナリと一緒に`releases/v${VERSION}/`に保存し、`gh release create`にも渡す。手で続きを行うときの案内にも足した。
- `.gitignore`：リポジトリの直下にできる`SHA256SUMS`を足した（チケットに無い変更。足さないと、次のリリースのクリーンな作業ツリーの検査に掛かる）。
- `scripts/install.sh`：
  - linux/x86_64以外は、ソースからのビルド（`go build`）を案内して終了コード1で終わる。
  - インストール先を決める#0009の処理は変えていない。
  - インストール先と同じディレクトリに`mktemp`で一時ファイルを作り、`trap`で後始末する。`SHA256SUMS`と照合し、一致しなければ失敗して既存のバイナリを残す。照合の道具が無いときと、`SHA256SUMS`を取得できないとき（v2.4.0以前のリリース）は、警告して続ける。照合の後に`chmod 755`と`mv -f`で置き換える。
- ドキュメント：DEVELOPMENT.mdの「Creating a Release」（事前の検査、VERSIONとNEWS.mdを先にコミットしてpushすること、最新のパッチ版のGoでのビルド、`SHA256SUMS`、任意のe2e）、README.mdのインストールの節（linux/amd64だけ、チェックサムの照合）、doc/SPEC.mdの12.2節と新しい12.2.1節「Release Artifacts」。
- 実装者の検証：
  - `make lint`、`go test ./...`、`bash -n scripts/create-release.sh`、`sh -n scripts/install.sh`が通った。shellcheckは入っていない。
  - `make build-release-linux`のバイナリは、`file`が"statically linked"、`ldd`が"not a dynamic executable"で、ビルドしたホストのパスは0か所だった（以前は11か所）。
  - 使い捨てのcloneで、create-release.shの中止の経路（変更のある作業ツリー、追跡していないファイル、`master`以外のブランチ、pushしていないコミット、古いGoへのno、VERSIONへのno）と、静的リンクの確認と`SHA256SUMS`の生成を確かめた。タグ付けと`gh release create`は実行していない。
  - スタブの`uname`と`curl`で、install.shの拒否（Linux/aarch64、Darwin/arm64）、照合の成功、不一致での失敗と既存のバイナリの保持、`SHA256SUMS`が無いときの続行を確かめた。
- 残る点（評価役の指摘、ブロックしない）：
  - install.shの「v2.5.0より前のリリース」という文言は、版番号を書き込んでいる。
  - 静的リンクの確認は、`file`か`ldd`があることを前提にする。
  - オフラインのときは、Goの版の確認が警告と問い合わせだけになる。

Evaluator: PASS — Sonnet評価役（`ticket:ticket-evaluator`。Codex CLIはログインしていないため使えなかった）。
- 評価役が自分で実行したもの：`make lint`、`go test ./...`、`bash -n`、`sh -n`、`make build-release-linux`と`file`、`ldd`。
- Goの版を求める部分を単独で実行し、go1.26.5に対してgo1.26.12を選ぶこと、壊れた入力でも`set -euo pipefail`の下で止まらず警告に回ることを確かめた。
- 使い捨てのcloneとローカルのbareのoriginで、create-release.shの中止の経路と`SHA256SUMS`の生成を確かめた。upstreamが無いときも分かりやすいメッセージで止まった。タグ付けとpushはしていない。
- dashの下でinstall.shを動かし、上の場合に加えて、バイナリのダウンロードの失敗でも既存のバイナリが残り、一時ファイルも残らないことを確かめた。

human-review: recommended（インストーラとリリーススクリプトの見える挙動が変わる。スクリプトには自動のテストが無く、確認は手作業による）

Review-state: ready-to-apply
