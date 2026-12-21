---
title: 拡張子が.epsのファイルをImageMagickが内容で判別して解釈し、TOP_DIR外のファイルを読み出せる
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：EPSプレビュー（`converter.go`、`server.go`の`handlePreview`）。

### 問題

1. `converter.go`の22行目（`identify -format "%w %h" path`）と63行目（`convert`にパスを渡す呼び出し）は、フォーマット接頭辞なしでパスを渡している。そのためImageMagickは`.eps`という拡張子ではなく、ファイル先頭のマジックバイトでコーダを選ぶ。
2. 中身がSVGの`.eps`ファイルは、ImageMagick内蔵のMSVGレンダラで処理される。このレンダラの`<image xlink:href>`は任意のコーダと任意の絶対パス（`text:/etc/passwd`、`msl:...`など）を受け付ける。TOP_DIRの検査（`resolvePath`）は`.eps`ファイル自身にしか効かない。
3. `convert`と`identify`には時間・並列数・キャンセルの制限もない（`exec.Command`をcontextなしで実行している）。この点は#0048と同じ方針で扱える。ただしEPSの変換側はこのチケットで扱う。
   - `{} loop`を含むEPSでGhostscriptが無限に動き続ける。クライアントが切断しても止まらない。
   - 通常のプレビューでもGhostscriptが2回（identifyとconvert）動く。結果のキャッシュはなく、ウォッチャーはファイルの変更のたびにプレビューを再読み込みさせる。
   - 変換結果のPNGは全量をメモリに載せている。

### 再現と根拠

以下はすべてサーバのコピー（127.0.0.1:4701、`--no-password`、ImageMagick 6.9.12-98、Ghostscript 10.02.1、Ubuntu既定のpolicy.xml）で再現した。

`top/svg.eps`の中身：

```
<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="612" height="792"><image xlink:href="text:/etc/passwd" x="0" y="0" width="612" height="792"/></svg>
```

- `curl http://127.0.0.1:4701/preview/svg.eps`が`200 image/png`（471x610）を返し、画像に`/etc/passwd`の各行（`root:x:0:0:root:/root:/bin/bash`など）が描画された。`identify top/svg.eps`は`SVG 400x100`と表示する。
- `xlink:href`に`msl:<アップロードしたファイル>`を指定するとMSLスクリプトのコーダに到達し、`convert`がコアダンプで異常終了した。MSLはファイルを書けるため任意ファイル書き込みも考えられるが、確認はしていない。
- 本物のPostScriptは`-dSAFER`のため危険度が低い。ただし`/tmp`配下のファイルは読めた（`(/tmp/.../outside/secret.txt) (r) file ... show`で`secret`が描画された）。
- 時間・並列数の制限がない点（再現済み）：`printf '%%!PS-Adobe-3.0 EPSF-3.0\n%%%%BoundingBox: 0 0 100 100\n{} loop\n' > loop.eps`に対する`curl -m 3 /preview/loop.eps`はタイムアウトし、その後も`pgrep -fa loop.eps`に`identify -format %w %h .../loop.eps`が残った（手で終了させる必要があった）。

### 影響

- 前提条件：ImageMagickがインストールされていること。攻撃者がTOP_DIRにファイルを置けること（`--allow-upload`で認証済みのユーザ、またはユーザがプレビューする信頼できないファイル）。#0042のスクリプト実行を経由すれば、ファイルの設置と結果の読み出しを自動化できる。
- 得られるもの：`/preview/<file>.eps`を取得するだけで、catscopeプロセスが読める任意のファイルの内容がPNGとして得られる。TOP_DIRの外へ完全に出られる。
- 時間・並列数の制限がないため、少数のリクエスト（または細工したファイルを1回開くこと）でCPUを使い続けさせられる。

### 直し方の案

- 案A：`identify`と`convert`の両方に`"eps:" + path`（または`"ps:"`）を渡してコーダを固定する。加えて、`%!PS`またはDOS EPSのバイナリヘッダ（`C5 D0 D3 C6`）で始まらないファイルは、コマンドを呼ぶ前に拒否する。最小の変更で済む。
- 案B：ImageMagickを使わず`gs -dSAFER -dEPSCrop -sDEVICE=png16m`を直接呼ぶ。コーダの攻撃面そのものがなくなる。ただしGhostscriptの存在検査と、寸法取得の作り直しが必要になる。
- 案C：`exec.CommandContext(r.Context(), ...)`に約20秒のタイムアウトを付け、`cmd.WaitDelay`を設定する。標準出力の上限（`io.LimitReader`）と小さなセマフォによる同時変換数の制限を加え、ImageMagickには`-limit time`/`-limit memory`を渡す。
- どの案でも、`.eps`に偽装したSVGを置く回帰テストを追加する。

### 関連

- 関連ファイル：`converter.go`、`server.go`の`handlePreview`（123〜141行目付近）
- 関連チケット：#0042（同一オリジンでのスクリプト実行。設置と結果の読み出しを自動化できる）、#0048（`/render`側の資源制限）
- 所見の記録：paths-1、paths-3（EPS変換の部分）。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/paths.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
