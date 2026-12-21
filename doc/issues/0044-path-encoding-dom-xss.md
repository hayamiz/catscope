---
title: フロントエンドがファイルパスをエンコードせずURLとinnerHTMLに入れ、特殊文字の名前で別ファイルを開きDOM XSSが起こる
type: bug
priority: high
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：`frontend/js/app.js`のプレビュー・ダウンロード・コピー。パス検査、XSS、フロントエンドの3人のレビュアーが、それぞれ独立に同じ問題を見つけた。

### 問題

1. URLにパスをそのまま連結している。`"/preview/" + this.path`、`"/render/" + ...`、`"/file/" + ...`、`"/save/" + ...`が`app.js`の349、356、358、372、376、386、395、492、509、520、819行目にある（364行目付近はEPSの代替リンク）。正しい`encodePath`（702行目付近）は`/api/lsdir/`とアップロードにしか使われていない。
   - `#`でURLが切れ、`?`以降がクエリになる（キャッシュ用の`?t=`も誤った位置に付く）。`%`単独は400になる。
   - `%41`のような列はサーバが復号するため、別のファイルが開かれる。ウィンドウの題とツリーには`p%41.txt`と表示されるのに、内容は`pA.txt`になる。ダウンロード、コピーも別のファイルを返す。
   - `a%2F..%2Fb`のような名前はTOP_DIR内の別のパスを指す（`resolvePath`によりTOP_DIRの外へは出ない）。
2. DOM XSS：EPSのプレビューがHTTP 501を返したとき（ImageMagickがない場合）、`app.js`の361〜365行目が`'<a href="/save/' + self.path + '">Download file</a>'`を`innerHTML`に代入する。パスはHTMLエスケープもURLエンコードもされていない。`app.js`中で動的な値を入れる`innerHTML`はここだけである。

### 再現と根拠

- URL（3人のレビュアーが再現）：
  - `curl /preview/p%41.txt`は`real-A`（`pA.txt`の内容）を返した。`p%41.txt`自体の内容は`x`。
  - `/preview/q#h.txt`と`/preview/q?x.txt`は404。
  - フロントエンドの調査では、`a#b.txt`は`GET /preview/a -> 404`、`100%.txt`は`400 Bad Request`、`pct%41.txt`と`pctA.txt`が両方あると、`pct%41.txt`をクリックしても`pctA.txt`がプレビューされダウンロードされた（ダウンロード名は`pctA.txt`）。ウォッチャーへの`watch`メッセージはJSONで送るため影響しない。
- DOM XSS（ブラウザで再現）：`"><img src=x onerror=(top.__pwned=top.__pwned||[]).push("name-eps")>.eps`という名前のファイルを置き、`convert`のないPATHでサーバを起動してクリックすると、マーカーがトップウィンドウに入った（`EPS-name (no ImageMagick, :4742) -> ["name-eps"]`）。ファイルの中身は関係なく、拡張子が画像に見える。

### 影響

- `#`、`?`、`%`を含む名前のファイルは、プレビュー、コピー、ダウンロードができない。`%41`のように別のファイルが表示される場合は、利用者に気付かれずに誤った内容が表示・保存される（なりすましの足がかり）。
- DOM XSSは、ImageMagickのないホストで、名前にHTMLを含む`.eps`ファイルがTOP_DIRにあり、ユーザがそれをクリックしたときに、トップレベルのcatscopeページでスクリプトが実行される。影響は#0042と同じ。

### 直し方の案

- 案A：すべてのURLの組み立てで、セグメントごとに`encodeURIComponent`をかける既存の`encodePath(path)`を使う。EPSの代替リンクは`createElement`、`textContent`、`setAttribute`で作り、`a.href = "/save/" + encodePath(self.path)`とする。
- `#`、`?`、`%`、`%41`、空白、非ASCIIの名前のe2eテストを追加する。ImageMagickのないサーバでのEPSの名前のテストも加える（#0069）。

### 関連

- 関連ファイル：`frontend/js/app.js`
- 関連チケット：#0042、#0066（`Content-Disposition`のエンコード）、#0069、#0073（EPS 501以外のエラー処理）
- 所見の記録：xss-2、xss-6、paths-11、frontbuild-2。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/xss.md`、`paths.md`、`frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
