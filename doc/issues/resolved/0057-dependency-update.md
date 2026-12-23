---
title: golang.org/x/net v0.26.0に到達可能な既知の脆弱性があり、go.modも整理されていない
type: chore
priority: medium
status: resolved
created: 2026-12-21
updated: 2026-12-23
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：依存関係（`go.mod`、`go.sum`）。HTTP担当、Go品質担当、フロントエンド・ビルド担当が、それぞれ`govulncheck`や`go mod tidy`で確認した。

### 問題

1. `go.mod`の17行目が`golang.org/x/net v0.26.0 // indirect`で、約2年半前のバージョンである。
2. `go.mod`は`go mod tidy`されていない。chroma、goldmark、bluemondayは`render.go`が直接importしているのに`// indirect`と記されている（11〜16行目）。`go mod tidy`は`go.mod`を変更し、`go.sum`にも`alecthomas/assert`、`repr`、`hexops/gotextdiff`のエントリを足す。
3. 非推奨の依存と未使用コード：`nhooyr.io/websocket`は`github.com/coder/websocket`に移行済みで非推奨（staticcheck SA1019。import pathを変えるだけの置き換え）。`mimetype.go`の`imageExtensions`、`isImageFile`は未使用（`deadcode`で確認）、`isTextFile`はテストからしか使われず、そのコメントは別の変数に付いている。`upload.go`の22行目の`defaultMaxUploadSize`は未使用（既定値は`main.go`の38行目の文字列`"100MB"`）。`converter.go`の15行目は`convert`だけを確認するが`identify`も実行しており、ImageMagick 7は`magick`しか入れない。
4. `toolchain`行がないため、リリースはインストール済みのGoでビルドされる。

### 再現と根拠

- `govulncheck`（`golang.org/x/vuln/cmd/govulncheck@latest ./...`。コピーで実行）：「Your code is affected by 25 vulnerabilities from 1 module and the Go standard library」。
  - **GO-2025-3595**（`golang.org/x/net/html`のトークナイザ。ウェブページ生成時の不適切な無害化。修正はx/net v0.38.0）が到達可能。呼び出しの経路は`render.go:93 renderMarkdown -> bluemonday.Policy.Sanitize -> html.Tokenizer.Next`で、信頼できないMarkdownのXSSサニタイザが依存するトークナイザである。bluemondayのUGCポリシーを通したサニタイザ回避になるかどうかは、テストしていない（推測の域を出ない）。
  - 他のx/netの勧告（v0.57.0〜v0.64.0で修正）は、`updater.go:38 http.Get`経由で到達可能。
  - 残りの到達可能な24件は、レビューに使ったローカルのGoツールチェーンgo1.26.5の標準ライブラリ由来である（修正はgo1.26.6〜1.26.12。例：「HTTP/1 server crash due to MaxBytesReader header race」、「Lack of limit on size of parsed Range headers」、`html/template`の修正3件、`net/http`、`crypto/tls`）。これらは、リリースをビルドするツールチェーンに依存し、リリースのビルドに使うツールチェーンは確認していない。
- `go mod verify`はすべてのモジュールが検証済み。`staticcheck ./...`でU1000とSA1019、`deadcode .`で`isTextFile`と`isImageFile`が報告された。

### 影響

- GO-2025-3595は、Markdownのプレビュー（`/render`）でサニタイザを通る経路にある。悪用の可否は未確認。標準ライブラリの勧告は、ビルドに使うGoのバージョンしだいで、`net/http`などの修正を含むため、リリースの安全性に関わる。

### 直し方の案

- `go get golang.org/x/net@latest && go mod tidy`を実行し、リリースは最新のパッチバージョンのGoでビルドする（`toolchain`ディレクティブを追加する）。
- `make lint`またはCIに、`govulncheck`と`go mod tidy`の差分の検査を加える。
- `nhooyr.io/websocket`を`github.com/coder/websocket`に置き換えるか、現状維持するかを決める。未使用コードを削除する。
- なお、更新後は`go test ./...`とe2eテストで退行がないことを確認する。

### 関連

- 関連ファイル：`go.mod`、`go.sum`、`render.go`、`mimetype.go`、`upload.go`、`converter.go`、`Makefile`
- 関連チケット：#0056（自己更新）、#0074（リリースビルド）、#0025（`go.mod`のGoバージョンの記載）
- 所見の記録：http-7、goquality-15、frontbuild-13。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/http.md`、`goquality.md`、`frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）

## Triage

- Complexity: medium
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 6 (go.mod, go.sum, Makefile, converter.go, mimetype.go, upload.go; websocketを移行するならwatcher.go、watcher_test.go、CLAUDE.md、doc/SPEC.md、hostcheck.goのコメントが加わる)
- Fix strategy: worktree
- Notes: x/netの更新と`go mod tidy`、未使用コードの削除、converter.goのコマンド名の修正は、仕様とテストから一意に決まる。`toolchain`行、govulncheckの組み込み先、websocketの移行の3点はリリース運用と開発依存に関わる判断で、推奨の既定値がある。標準ライブラリの24件はgo.modでなく、リリースをビルドするGoのバージョンで決まる。

## Implementation Notes

### 調査結果

- ローカルのGoは`go1.26.5`、`GOTOOLCHAIN=auto`、`GOPROXY`は`https://proxy.golang.org,direct`。最新のパッチ版はネットワークなしでは判断できない（チケットに記した修正版go1.26.6〜1.26.12が根拠）。
- `go.mod`は`go 1.25.0`で、`toolchain`行はない。
- websocketが使うAPIは、`watcher.go`の`websocket.Conn`、`websocket.Accept(w, r, nil)`、`conn.Write(ctx, websocket.MessageText, data)`と、`watcher_test.go`の`websocket.Dial`、`websocket.DialOptions`、`conn.Close(websocket.StatusNormalClosure, "")`。いずれも`github.com/coder/websocket`に同名である（nhooyrのフォーク）。ただし、ローカルのモジュールキャッシュにないため、コンパイルは確かめていない。
- `govulncheck`、`staticcheck`、`deadcode`はこの環境に入っていない。CI（`.github/workflows`）もない。

### 各項目の判定

| 項目 | 機械的か | リリース前に必要か |
|---|---|---|
| x/netの更新と`go mod tidy` | 機械的 | 必要（GO-2025-3595がMarkdownのサニタイザの経路で到達可能） |
| `toolchain`行 | 判断が必要（決めること1） | 不要（ビルド環境側の対処で足りる。#0074と連携） |
| govulncheckとtidyの検査 | 判断が必要（決めること2） | 不要（別ターゲットなら安価に入れられる） |
| websocketの移行 | 判断が必要（決めること3） | 不要（分割できる） |
| 未使用コードの削除 | 機械的 | 任意（低リスク。同じ変更に含める） |
| converter.goの`convert`/`identify`/`magick` | 機械的 | 任意（ImageMagick 7だけの環境で変換が働かない実害がある。含める） |

### 実装方針（リリース前の最小範囲）

1. `go get golang.org/x/net@latest`、続けて`go mod tidy`を実行する。`go.mod`と`go.sum`だけが変わることと、x/netに伴う他のモジュールの更新が許容できる範囲であることを差分で確かめる。
2. 未使用コードを削除する。
   - `mimetype.go`の`imageExtensions`と`isImageFile`。
   - `isTextFile`はテストからしか使われない。テストの意味が残るかを確かめたうえで削除するか、コメントを正しい変数に付け直す。
   - `upload.go`の`defaultMaxUploadSize`。既定値は`main.go`の文字列`"100MB"`で、doc/SPEC.mdの記載と一致することを確かめる。
3. `converter.go`のImageMagickの検出を直す。`magick`があれば`magick convert`と`magick identify`を使い、なければ`convert`と`identify`にフォールバックする。検出とコマンドの実行の両方をそろえ、PATHを細工した単体テストで両方の場合を確かめる。
4. Makefileに`tidy-check`（tidyの後に`git diff --exit-code go.mod go.sum`）と`vuln`（`go run golang.org/x/vuln/cmd/govulncheck@latest ./...`。ネットワークが必要な旨をhelpに書く）を足す。`make lint`には含めない。
5. `toolchain`行は足さない。標準ライブラリの勧告は、リリースを最新のパッチ版のGoでビルドして解消する。その手順とGoのバージョンの検査は#0074の範囲で扱う。

### 代替案とトレードオフ

- `toolchain`行を足す案は、ビルドの再現性が上がる代わりに、`GOTOOLCHAIN=auto`での自動ダウンロード（ネットワークと数十MB）が起こり、パッチ版のたびにgo.modの更新が必要になる。`go`ディレクティブを上げる案は、利用者が必要とするGoのバージョンも上がる（#0025に関係する）。
- govulncheckを`make lint`に入れる案は、lintがネットワークに依存し、脆弱性DBの更新で結果が日によって変わる。tool依存としてgo.modに固定する案は、go.sumと依存が増える。
- websocketを移行する場合は、import pathの置き換え、`go mod tidy`、doc/SPEC.mdとCLAUDE.mdのTech Stack、hostcheck.goのコメントの更新が必要になる。staticcheckのSA1019は移行するまで残る。

### 決めること

1. `toolchain`行：足さず、リリースを作るGoのバージョンを#0074の側で扱う（推奨。ビルドがネットワークに依存しない）か、`toolchain go1.26.x`を足すか。
2. govulncheck：`make vuln`の別ターゲットにする（推奨。`make lint`はオフラインで変わらず動く）か、`make lint`に含めるか、リリーススクリプトでだけ実行するか。
3. websocketの移行：今回は見送り、別チケットに切り出す（推奨。リリースを止める理由がなく、新しい依存の取得が必要）か、今回移行するか。

### 決定事項（2026-12-23の聞き取り）

すべて推奨の既定値とした。

1. `toolchain`行は足さない。v2.5.0は、標準ライブラリの勧告が直った最新のパッチ版のGoでビルドする。
2. govulncheckは`make lint`に入れず、`make vuln`の別ターゲットとして足す。`make tidy-check`も足す。
3. `nhooyr.io/websocket`から`github.com/coder/websocket`への移行は、別チケットに切り出す。
4. 今回の範囲は「実装方針（リリース前の最小範囲）」の1〜5とする。

### 検証手順

1. `go mod tidy`の後、`git diff go.mod go.sum`で意図しない変更がないことを確かめる。
2. `make lint`と`go test ./...`を実行する。
3. ネットワークが使える環境で`govulncheck ./...`を実行し、GO-2025-3595とx/netの勧告が消えたことを確かめる。標準ライブラリの勧告は、リリースに使うGoのバージョンで確かめる。
4. e2eテストを実行し、Markdownのプレビュー（`/render/`）に退行がないことを確かめる。

## Resolution

ブランチ`ticket/0057-dependency-update`のコミットfe64c2d、92f025d、aa6f230、67332acで実装した（10ファイル、150行の追加と67行の削除）。

- `go.mod`、`go.sum`：`go get golang.org/x/net@latest`と`go mod tidy`を実行した。
  - golang.org/x/netはv0.26.0からv0.65.0、golang.org/x/sysはv0.42.0からv0.51.0、golang.org/x/termはv0.41.0からv0.49.0になった。
  - chroma、bluemonday、goldmarkは`// indirect`が外れ、直接の依存になった。
  - x/net v0.65.0が`go 1.26.0`を求めるため、`go`ディレクティブが`1.25.0`から`1.26.0`に上がった（決定事項に無い変化。下の「残る点」を参照）。`toolchain`行は足していない。
- 未使用のコードの削除：`mimetype.go`の`imageExtensions`、`isImageFile`、`isTextFile`、`textExtensions`と、`mimetype_test.go`の`TestIsTextFile`、`upload.go`の`defaultMaxUploadSize`。`isTextFile`は本番のコードから呼ばれず、テストも本番の動きを守っていなかったので、コメントを付け直さずに消した。既定の上限は`main.go`の`"100MB"`とdoc/SPEC.mdで一致している。
- `converter.go`：新しい`imageMagickCommand(tool)`を、検出（`hasImageMagick`）と実行（`getImageDimensions`、`convertEPSToPNG`）の両方で使う。`magick`があれば`magick convert`と`magick identify`を使い、無ければ`convert`と`identify`の両方があるときだけ使う。どちらも無いときは従来どおり`errImageMagickUnavailable`（501）を返す。doc/SPEC.mdの8.1節とEPSのプレビューの手順を直した。
- `Makefile`：`vuln`（`go run golang.org/x/vuln/cmd/govulncheck@latest ./...`。ネットワークが必要）と`tidy-check`（`go mod tidy -diff`。ファイルを書き換えない）を、別の`.PHONY`の行と一緒に足した。`make lint`には入れていない。DEVELOPMENT.mdのmakeのターゲットの一覧に足した。
- テスト：`converter_test.go`に、PATHを一時ディレクトリのスタブに限った`TestImageMagickDetection`（無し、`magick`だけ、`convert`と`identify`、`convert`だけ、`identify`だけ、両方あるときの`magick`の優先の6件）と`TestGetImageDimensions_Magick`を足した。どのプログラムが実行されたかをスタブの出力で確かめる。実装者は、修正前の`converter.go`で3件が失敗することを確かめた。
- 実装者の検証：`make lint`、`go test ./...`、`make tidy-check`が通り、e2eは88件すべて成功した。
- `make vuln`の結果：
  - golang.org/x/netの勧告（GO-2025-3595を含む）は無くなった。
  - 残るのは、ローカルのgo1.26.5の標準ライブラリの勧告24件で、すべてgo1.26.12で直る（2026-12-23時点の最新のパッチ版）。v2.5.0はgo1.26.12でビルドする（#0074のリリーススクリプトが確かめる）。
  - ほかに、importしているが呼び出していないパッケージの勧告が4件ある（到達しない）。
  - `make vuln`は勧告があると終了コード3で失敗する。
- 残る点：
  - `go`ディレクティブが`1.26.0`になり、Go 1.25ではビルドできなくなった。x/net v0.58.0までは`go 1.25.0`のままだが、それでx/netの勧告がすべて直るかは確かめていない。Goはいま1.26系が最新の安定版の一つで、利用者に配るのはバイナリなので、このまま受け入れる案を推す。#0025（CLAUDE.mdのGoの版）と#0075（Dockerfileの`Go 1.23.6`）の記載はさらに古くなる。
  - `nhooyr.io/websocket`から`github.com/coder/websocket`への移行は、決定事項どおり別のチケットに切り出す（未作成）。

Evaluator: PASS — Sonnet評価役（`ticket:ticket-evaluator`。Codex CLIはログインしていないため使えなかった）。
- 評価役が自分で実行したもの：`make lint`、`go test -count=1 ./...`、`make tidy-check`（実行の後も作業ツリーが変わらないこと）、e2e（ポート4613と4614、88件すべて成功）、`make vuln`。
- モジュールキャッシュの`v0.65.0.mod`で、x/netが`go 1.26.0`を求めることを確かめた（v0.53.0〜v0.58.0は`go 1.25.0`、v0.60.0以降は`go 1.26.0`）。
- `converter.go`のすべての呼び出しが同じ検出の結果を使い、引数の順序が変わっていないこと、ImageMagickが無いときに501の経路が残ることを確かめた。消した識別子への参照がGoのコードに残っていないことも確かめた（`frontend/js/app.js`の同名の関数は別物）。

human-review: recommended（`go`ディレクティブの引き上げは、ソースからビルドする人の必要なGoの版を変える）

Review-state: ready-to-apply
