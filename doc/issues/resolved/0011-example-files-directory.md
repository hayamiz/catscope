---
title: 手動テスト用のサンプルファイルのディレクトリを作成する
type: chore
priority: low
status: resolved
created: 2026-04-17
updated: 2026-04-18
---

## Description

catscopeのファイル閲覧とプレビューの機能を手動でテスト・確認するために、さまざまな種類のサンプルファイルを収めた`examples/`ディレクトリを作成する。

### 背景

現在、手動で確認するための標準的なテストファイルの集まりがない。開発者やテスト担当者は、機能の動作を確認するたびに、その場しのぎのファイルを自分で作らなければならない。整理された`examples/`ディレクトリがあれば、変更後にすべての対応ファイル形式とエッジケースを、一貫して再現可能な方法で確認できる。

このディレクトリはリポジトリにコミットするが、開発専用なのでリリースビルドからは除外する。

### 想定するディレクトリ構成

```
examples/
├── images/
│   ├── sample.jpg          (ImageMagick generated, gradient+shape, ~2KB)
│   ├── sample.png          (ImageMagick generated, gradient+shape with transparency, ~3KB)
│   ├── sample.gif          (ImageMagick generated, animated 3-frame color cycle, ~1KB)
│   ├── sample.webp         (ImageMagick generated, gradient+shapes, <1KB)
│   └── sample.svg          (hand-crafted night scene: gradients, shapes, text, ~2KB)
├── documents/
│   ├── sample.pdf          (generated from README.md via pandoc+weasyprint)
│   └── sample.eps          (self-created minimal EPS or converted from CC0 Openclipart SVG)
├── text/
│   ├── sample.txt
│   ├── sample.md           (headings, code blocks, ASCII art, tables, inline code)
│   ├── sample.log
│   ├── sample.json         (nested structures)
│   ├── sample.yaml         (nested structures)
│   ├── sample.toml
│   ├── sample.xml
│   ├── sample.csv          (headers, multiple rows, numeric+string columns)
│   ├── sample.tsv          (headers, multiple rows, numeric+string columns)
│   └── sample.html         (generated from README.md via pandoc --standalone)
├── code/
│   ├── sample.go
│   ├── sample.py
│   ├── sample.js
│   ├── sample.c
│   ├── sample.sql
│   ├── Makefile
│   └── Dockerfile
├── video/
│   ├── sample.mp4          (ffmpeg SMPTE color bars, 320x240, 2s, ~3.4KB)
│   ├── sample.webm         (ffmpeg SMPTE color bars, 320x240, 2s, ~1.5KB)
│   ├── sample.avi          (ffmpeg SMPTE color bars, 320x240, 2s, ~57KB)
│   └── sample.mov          (ffmpeg SMPTE color bars, 320x240, 2s, ~3.3KB)
├── edge-cases/
│   ├── .hidden-file
│   ├── no-extension
│   ├── empty-file.txt      (0 bytes)
│   ├── unicode-名前.txt     (Unicode filename)
│   ├── large-file.txt      (generated, >1MB of text)
│   └── binary-file.bin     (non-text binary)
├── generate.sh             (reproducible generation script for binary assets)
└── README.md                (describes the purpose and contents)
```

### 内容の指針

- ファイルには、単なる「hello world」ではなく、意味があり代表的な内容を持たせる。
- Markdownファイルには、見出し、コードブロック、ASCIIアートの図、表、インラインコードを含め、描画のエッジケースを検証できるようにする（#0002に関連）。
- CSV／TSVファイルには、ヘッダ、複数の行、数値と文字列の列を持たせ、テーブルビューア（ソート、配置）をテストできるようにする。
- JSON／YAMLには、入れ子の構造を持たせる。
- エッジケースのファイルは、境界条件（隠しファイル、拡張子なし、空ファイル、Unicodeのファイル名、大きなファイル、バイナリの判定）をテストするものにする。
- 画像ファイルはImageMagickでプログラムから生成する（グラデーションと図形の重ね合わせ、それぞれ約1〜3KB）。SVGは手作りする。
- 動画ファイルは、ffmpegでSMPTEカラーバーのテストパターン（320x240、10fps、2秒）として生成する。4形式の合計は約66KBである。
- `generate.sh`スクリプトで、すべてのバイナリアセット（画像、動画、PDF、HTML）の生成手順を文書化し、再現できるようにする。

## Triage

- Complexity: medium
- Mechanical fix: yes
- Requires user decision: no
- Notes: 調査はすべて完了し、決定事項も解決済みである（2026-04-18に再トリアージ）。詳細は下のImplementation Notesの実装計画を参照。外部アセットのダウンロードは不要で、バイナリファイルはすべて自前で生成するため、ライセンス上の懸念はない。ファイル数が約35と多いため規模はmediumだが、個々のファイルの作成は簡単である。（2026-04-18時点のトリアージ）

## Implementation Notes

### 実装計画


#### 画像（ImageMagick。すべて動作確認済みで、devcontainerにはImageMagick 6.9.12がある）

```bash
# JPG - purple gradient with translucent circle (~1.8KB)
convert -size 100x100 gradient:'#667eea'-'#764ba2' \
  -fill 'rgba(255,255,255,0.5)' -draw 'circle 50,50 50,25' sample.jpg

# PNG - pink gradient with translucent triangle (~3.4KB)
convert -size 100x100 gradient:'#f093fb'-'#f5576c' \
  -fill 'rgba(255,255,255,0.3)' -draw 'polygon 50,10 90,90 10,90' sample.png

# GIF - animated 3-frame color cycle (~948 bytes)
convert -size 100x100 -delay 30 \
  \( xc:none -fill '#E91E63' -draw 'circle 50,50 50,20' \) \
  \( xc:none -fill '#2196F3' -draw 'circle 50,50 50,20' \) \
  \( xc:none -fill '#4CAF50' -draw 'circle 50,50 50,20' \) \
  -loop 0 sample.gif

# WEBP - green gradient with circle and square (~320 bytes)
convert -size 100x100 gradient:'#43e97b'-'#38f9d7' \
  -fill 'rgba(0,0,0,0.2)' -draw 'circle 30,30 30,15' \
  -fill 'rgba(255,255,255,0.3)' -draw 'rectangle 55,55 85,85' sample.webp
```

#### SVG（手作り、約2KB）

`linearGradient`、`radialGradient`、`circle`、`rect`、`polygon`、`text`、`opacity`、`viewBox`を使った、自己完結の夜景。外部への依存はない。

#### EPS

次の2案がある（どちらもライセンス上の曖昧さを避けられる）。

1. 自作の最小のEPSファイル（単純なPostScriptの描画コマンド）。最も簡単
2. OpenclipartのCC0のSVGを`inkscape --export-type=eps`で変換する

推奨：依存がまったく要らない案1（自作）。

#### 動画（ffmpeg。SMPTEカラーバー、320x240、10fps、2秒）

```bash
# MP4 (~3.4KB)
ffmpeg -f lavfi -i "smptebars=size=320x240:rate=10:duration=2" \
  -c:v libx264 -preset ultrafast -crf 30 -pix_fmt yuv420p -movflags +faststart sample.mp4

# WebM (~1.5KB)
ffmpeg -f lavfi -i "smptebars=size=320x240:rate=10:duration=2" \
  -c:v libvpx-vp9 -crf 40 -b:v 0 -pix_fmt yuv420p sample.webm

# AVI (~57KB)
ffmpeg -f lavfi -i "smptebars=size=320x240:rate=10:duration=2" \
  -c:v mjpeg -q:v 15 -pix_fmt yuvj420p sample.avi

# MOV (~3.3KB)
ffmpeg -f lavfi -i "smptebars=size=320x240:rate=10:duration=2" \
  -c:v libx264 -preset ultrafast -crf 30 -pix_fmt yuv420p sample.mov
```

注：catscopeは現在、動画のプレビューに対応していない（#0013を作成予定）。動画ファイルは、ファイル一覧とダウンロードのテストのために含める。

#### PDFとHTML（pandoc）

```bash
# HTML (standalone with embedded CSS)
pandoc README.md -o examples/text/sample.html --standalone --from=gfm

# PDF (requires weasyprint or typst as PDF engine)
pandoc README.md -o examples/documents/sample.pdf --pdf-engine=weasyprint
```

devcontainerには、`apt install pandoc weasyprint`（約200〜400MB）か、より軽い`pandoc + typst`（約50MB）が必要である。

#### テキスト・コード・設定ファイル

すべて手書きする。コードファイルはhello-worldレベルのサンプルにする。設定ファイル（JSON、YAML、TOML、XML）は、入れ子の構造を持つ任意の設定にする。MarkdownはGitHub wikiの構文リファレンスの形式に従う。

#### generate.sh

すべてのバイナリアセット（画像、動画、PDF、HTML）を再現するシェルスクリプト。生成済みのファイルも併せてコミットするため、ツールが必要なのは再生成するときだけである。

## Resolution

調査の後に、次の決定を確定した（2026-04-18）。

- **コードファイル**：各言語についてhello-worldレベルのサンプルにする。
- **画像**：すべてImageMagickで生成する（グラデーションと図形の重ね合わせ）。外部からのダウンロードは不要で、ライセンス上の懸念もまったくない。
- **SVG**：グラデーション、図形、テキスト、不透明度を使う、自己完結の手作りの情景（約2KB）にする。
- **EPS**：自作の最小のEPSファイル（単純なPostScriptの描画）にする。tiger.epsのライセンス上の曖昧さを避けられる。
- **動画**：ffmpegで生成したSMPTEカラーバーを、MP4／WebM／AVI／MOVで用意する。4つの合計は約66KBである。
- **Markdown**：GitHub wikiの構文リファレンスの形式（見出し、コードブロック、ASCIIアート、表）にする。
- **設定ファイル**（JSON／YAML／TOML／XML）：入れ子の構造と変化を持つ、任意の設定にする。
- **HTML**：catscopeのREADME.mdから`pandoc --standalone --from=gfm`で生成する。
- **PDF**：catscopeのREADME.mdから`pandoc --pdf-engine=weasyprint`で生成する。
- **generate.sh**：すべてのバイナリアセットの生成を再現できるスクリプトにする。

6つのサブディレクトリにまたがる34ファイルの`examples/`ディレクトリを作成した。内訳は、画像（5ファイル、ImageMagickと手作りのSVG）、ドキュメント（EPS 1ファイル）、テキスト（MD、JSON、YAML、TOML、XML、CSV、TSV、log、txtの9ファイル）、コード（Go、Python、JS、C、SQL、Makefile、Dockerfileの7ファイル）、動画（ffmpegのSMPTEバー、4ファイル）、エッジケース（隠しファイル、拡張子なし、空、Unicode、大きなファイル、バイナリを含む6ファイル）である。`generate.sh`スクリプトと`README.md`も追加した。PDFとHTMLの生成は、devcontainerにpandocがないため見送った。
