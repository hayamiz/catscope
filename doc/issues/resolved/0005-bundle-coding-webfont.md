---
title: 等幅表示用にコーディング向けWebフォントを同梱する
type: feature
priority: medium
status: resolved
created: 2026-04-17
updated: 2026-04-18
---

## Description

Windowsの既定の等幅フォント（Consolas、Courier Newなど）は、コードやASCIIアートの可読性が低い。catscopeは、コーディング向けの高品質な等幅Webフォントをバイナリに同梱（`go:embed`）し、コードブロック、テキストファイルのプレビュー、ASCIIアートなど、すべての等幅表示の既定フォントとして使うべきである。

### 背景

catscopeは、すべてのアセットを`go:embed`で埋め込み、CDNに依存しない自己完結のバイナリである。Webフォントを同梱すれば、どのプラットフォームでも一貫して読みやすい等幅表示になる。システムの既定フォントが好ましくないWindowsでは特に重要である。また、罫線文字を適切に扱える信頼できる等幅フォントを提供することで、#0002（ASCIIアートの桁揃え）の支えにもなる。

ライセンス遵守は不可欠である。フォントのライセンスはバイナリの一部としての再配布を明示的に許可していなければならず、ライセンス文は配布物に含める必要がある。

### 要件

1. **フォントの選定**：次の条件を満たす等幅フォントを調査して選ぶ。
   - コーディング向けに設計され、`0/O`、`1/l/I`のような似た文字を明確に区別できる。
   - バイナリ配布への同梱を許可する寛容なオープンソースライセンス（SIL Open Font License、Apache 2.0など）である。
   - 広い文字範囲（ラテン文字、罫線文字、一般的な記号）に対応している。
   - 効率的な配信のためWOFF2形式で入手できる。
   - ファイルサイズが妥当である（標準ウェイトのWOFF2で200KB未満が望ましい）。
2. **同梱**：他の静的アセットと同様に、`frontend/`ディレクトリのフォントファイルを`go:embed`で埋め込む。
3. **CSSとの統合**：スタイルシートに`@font-face`ルールを定義し、すべての等幅の文脈（`pre`、`code`、`.text-preview`など）に、システムの等幅フォントをフォールバックとして指定したうえで適用する。
4. **ライセンスの遵守**：フォントのライセンスファイルをリポジトリに含め、適切な帰属表示（about／クレジット欄や`THIRD_PARTY_LICENSES`ファイルなど）を行う。

### 評価対象の候補フォント

| フォント | ライセンス | 備考 |
|---|---|---|
| **JetBrains Mono** | SIL OFL 1.1 | 人気のコーディング用フォント、リガチャ対応、WOFF2で約95KB |
| **Fira Code** | SIL OFL 1.1 | 広く使われている、リガチャ対応、WOFF2で約130KB |
| **Source Code Pro** | SIL OFL 1.1 | Adobe製、すっきりした設計、WOFF2で約60KB |
| **IBM Plex Mono** | SIL OFL 1.1 | IBMのデザイン言語、WOFF2で約70KB |
| **Hack** | MIT | ソースコード向けに設計、WOFF2で約100KB |

## Triage

- Complexity: high
- Mechanical fix: yes
- Requires user decision: no
- Notes: 設計上の判断はすべて解決済みである（2026-04-18に再トリアージ）。ユーザーが同梱するフォントとして指定したのは、**Fira Code、Ubuntu Mono、Victor Mono（斜体のobliqueを除く）**である。Victor Monoのobliqueを調べた結果、省略は妥当だと確認できた。標準のHTML要素やCSSルールに、既定で`font-style: oblique`を使うものはなく、catscopeにはobliqueの描画を引き起こすものがない。Google Fonts、Fontsource、公式のVictor Mono npmパッケージも、いずれもobliqueを除外している。万一obliqueが要求されても、ブラウザがitalic（筆記体）を代わりに使うため、CSSのフォールバックは問題なく働く。obliqueを省けば、機能を損なわずにVictor Mono全体の33%にあたる521KBを節約できる。**解決済みの決定事項**は次のとおり。フォントはFira Code（可変フォント、約110KB）、Ubuntu Mono（4ファイル、約443KB）、Victor Monoの直立体とitalic（14ファイル、約1,072KB）で、フォントの合計は約1.6MB（現在13MBのバイナリの約12%）。適用範囲はファイルプレビューウィンドウ内のすべての等幅表示のみ（サイドバーは対象外）。フォント選択UIはヘッダのドロップダウン`<select>`で、`localStorage`に保存する。ライセンスはリポジトリ直下の単一の`THIRD_PARTY_LICENSES`ファイルにまとめる。実装計画は9段階の順序立てた手順として、下のImplementation Notesに記載した。**見積もり工数**は約4〜6時間である。フォントの入手、19個のフォントファイルの`@font-face`宣言、iframeへのスタイル注入、Playwrightテストがあるため、複雑さは高い。（2026-04-18時点のトリアージ）

## Implementation Notes

### Q1：同梱するフォントとウェイトの種類

**状態：解決済み。**

**ユーザーの決定**：Fira Code、Ubuntu Mono、Victor Mono。すべてのウェイトを同梱する。ファイルサイズの上限は設けない。Victor Monoはobliqueを除く。

#### Fira Code（SIL OFL 1.1）

- **ウェイト**：Light、Regular、Medium、SemiBold、Bold（5種類）。italicはない。
- **可変フォント**：あり（1ファイルですべてのウェイトを網羅できる）。
- **罫線文字**：非常に良好。コンソールUI、Powerlineのグリフ、罫線文字のために設計されている。
- **主な特徴**：プログラミング用リガチャ、31種類の異体字、10種類のスタイルセット。
- **推奨**：可変フォント（約110KB）を同梱する。1ファイルで5種類のウェイトすべてを網羅できる。

#### Ubuntu Mono（Ubuntu Font License 1.0）

- **ウェイト**：Regular、Bold（それぞれにitalicがあり、計4スタイル）。
- **罫線文字**：含まれる。ラテン文字、キリル文字、ギリシャ文字、一般的な記号を網羅する1,200グリフを持つ。
- **主な特徴**：すっきりしたヒューマニストの書体で、0/O/l/1を明確に区別できる。
- **WOFF2のサイズ**：合計約443KB（4ファイル）。

#### Victor Mono（SIL OFL 1.1）

- **ウェイト**：Thin、ExtraLight、Light、Regular、Medium、SemiBold、Bold（7種類）。
- **スタイル**：直立体とitalic（筆記体）のみ。obliqueは、ユーザーの決定と調査結果に基づいて除外する。
- **主な特徴**：独特な筆記体のitalic、8種類のスタイルセット、プログラミング用リガチャ。
- **WOFF2のサイズ**：直立体が約480KB、italicが約592KBで、**14ファイル、計約1,072KB**。

#### バイナリサイズへの影響の合計

| フォント | ファイル数 | サイズ |
|---|---|---|
| Fira Code（可変） | 1 | 約110KB |
| Ubuntu Mono | 4 | 約443KB |
| Victor Mono（直立体とitalic） | 14 | 約1,072KB |
| **合計** | **19** | **約1.6MB** |

現在13MBのバイナリに対して約12%の増加になる。開発者向けツールとしては妥当な範囲である。

### Q2：フォント選択UIの配置

**推奨：ヘッダのドロップダウン（タイトルバーへのインライン配置）**

`#header`バーに`<select>`要素を追加する。現在のヘッダの構造（`frontend/index.html`の10行目）は、アプリ名、バージョンのspan、任意のログアウトボタンからなる。フォント選択はバージョンとログアウトボタンの間に置く。

- **長所**：すぐに目に入り、操作できる。新しいパネルやモーダルが不要である。最小限のUIという方針と合う。実装が簡単（JSが約20行、CSSが約10行）。
- **短所**：ヘッダの場所を取る。ただし、現在のヘッダには十分な余裕がある。
- **実装**：`<select>`には、同梱するフォントファミリごとに`<option>`を1つ置く。変更時に、`:root`のCSSカスタムプロパティ（`--catscope-mono-font`）を更新し、開いているiframeのプレビューウィンドウにスタイルを再注入する。

ユーザーはこの方針を確認済みである（「この方針を採用」）。

### Q3：永続化の仕組み

**推奨：`localStorage`**

- catscopeはlocalhostで動く単一ユーザー向けの開発ツールであり、ユーザーアカウントもサーバ側のセッションもない。
- `localStorage`は、クライアント側でキーと値を永続化する標準のWeb APIである。
- 保存形式は`localStorage.setItem("catscope-font", "JetBrains Mono")`とする。
- ページの読み込み時に保存値を読み、描画の前に適用して、スタイルが未適用のフォントが一瞬表示されるのを防ぐ。
- `localStorage`が使えない場合（プライベートブラウジングなど）は、既定のフォントに穏当にフォールバックする。
- サーバ側での永続化は、この用途では利点がなく、複雑さを増すだけである。

### Q4：適用範囲

**ユーザーが確認済み**：ファイルプレビューウィンドウ内のみ。

ユーザーの元の指示：

> scope of application はファイルウィンドウ内で表示する全てのmonospaceを対象

具体的には次のとおりである。

1. **CSSの`.csv-table`ルール**（`frontend/css/style.css`の215行目）：現在は`"SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace`を使っている。選択したフォントをCSSカスタムプロパティ経由で使うように更新する。
2. **テキストプレビューのiframe**：テキストファイルは、`PreviewWindow.prototype.loadContent`（`frontend/js/app.js`）が作る`<iframe>`要素に描画される。iframeは同一オリジンなので、読み込み後に`iframe.contentDocument`へ、`@font-face`宣言と`body { font-family: ... }`ルールを含む`<style>`タグを注入する。
3. **サイドバーのファイルツリー**（`#sidebar`）は、システムのサンセリフのフォントスタックを使っており、**対象外**である。

### Q5：ライセンスファイルの方針

**推奨：リポジトリ直下の単一の`THIRD_PARTY_LICENSES`ファイル**

- サードパーティのアセットを同梱するGoプロジェクトでは標準的な方法である。
- 形式：各フォントの著作権表示とライセンス全文を、明確な見出しで区切って連結する。
- 複数のフォントが同じライセンス（SIL OFL 1.1など）を共有する場合は、ライセンス文を1回だけ載せ、対象のフォントを列挙する注記を添えればよい。

### 実装計画（順序立てた手順）

すべての決定が解決済みである。実装は次の順で進める。

1. **フォントファイルの追加**：`frontend/fonts/`ディレクトリを作り、WOFF2ファイルをダウンロードして置く。`main.go`（13行目）にある既存の`go:embed frontend`ディレクティブが自動的に含める。`server.go`の`handleAssets()`ハンドラは、すでに`frontend/`を`/assets/`で配信しているため、バックエンドを変更せずにフォントを`/assets/fonts/*.woff2`で利用できる。
2. **`@font-face`ルールの追加**：`frontend/css/style.css`に、同梱する各フォントファミリとウェイトの`@font-face`宣言を追加する。読み込み中に文字が見えなくなるのを防ぐため、`font-display: swap`を使う。
3. **CSSカスタムプロパティの追加**：`:root`に`--catscope-mono-font`を既定値つきで定義する。`.csv-table`の`font-family`ルールを、このプロパティを使い、システムの等幅フォントをフォールバックとする形に更新する。
4. **フォント選択UIの追加**：`frontend/index.html`の`#header`のdivに`<select id="font-selector">`を追加する。`frontend/js/app.js`には、selectを構築し、`localStorage`から値を読み、変更を処理する初期化コードを追加する。
5. **iframeへのフォント注入の処理**：`PreviewWindow.prototype.loadContent`で、テキスト用iframeを作った後に`onload`ハンドラを追加し、`@font-face`ルールと選択したfont-familyをiframeのドキュメントに注入する。
6. **設定の永続化**：フォント選択の変更時に`localStorage`へ保存する。ページの読み込み時に、ウィンドウを作る前に読み出して適用する。
7. **`THIRD_PARTY_LICENSES`の追加**：選んだフォントのライセンス文を含むライセンスファイルを、リポジトリ直下に作る。
8. **SPEC.mdの更新**：同梱フォント、フォント選択UI、新しい`/assets/fonts/`パスの節を追加する。
9. **テスト**：次の項目のPlaywrightテストを追加する。フォント選択の表示、フォント変更の再読み込み後の保持、CSVテーブルとテキストiframeの内容における正しいfont-family。

## Resolution

Fira Code（可変、110KB）、Ubuntu Mono（4ファイル、107KB）、Victor Mono（可変2ファイル、56KB）をWOFF2として`frontend/fonts/`に同梱した。`style.css`に`@font-face`ルールとCSSカスタムプロパティ`--catscope-mono-font`を追加した。ヘッダに`<select id="font-selector">`を追加し、`localStorage`で選択を保持する。テキストプレビューのiframe用に`injectFontIntoIframe()`を追加した。`.csv-table`はCSSカスタムプロパティを使うように更新した。`THIRD_PARTY_LICENSES`ファイルは、コンテンツフィルタの制約のため#0013に先送りした。
