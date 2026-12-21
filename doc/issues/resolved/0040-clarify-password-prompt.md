---
title: 起動時のパスワードの入力で、何のためのパスワードかを示す
type: enhancement
priority: medium
status: resolved
created: 2026-12-21
updated: 2026-12-21
---

## Description

起動すると、説明なしに`Enter password:`とだけ表示される。このため、何のパスワードを求められているのかが分かりにくい。`sudo`のようにサーバのアカウントの既存のパスワードを求められていると誤解しやすい。実際には、ここで新しく決めたパスワードを、ブラウザのログイン画面で入力して公開ディレクトリを閲覧する。プロンプトの表示を改め、何を入力するのかが利用者に分かるようにする。

### 今の動き

端末には次の順で表示される。プロンプトの時点では、公開するディレクトリもURLもまだ表示されていない。

```
Enter password:
Confirm password:
Enable file upload? [y/N]:
（--quietでなければバナー）
Catscope vX.Y.Z
Serving files from: /path/to/top_dir
Listening on: http://127.0.0.1:4567
Upload: disabled
```

- プロンプトは`promptPassword`（`auth.go`の80行目と90行目）が標準エラーに出す。
- `Serving files from:`と`Listening on:`は、プロンプトとアップロードの質問の後に`main.go`の138行目以降が標準出力に出す。
- ブラウザのログイン画面（`frontend/login.html`）は、`Authentication Required`という見出しと、`Password`というplaceholderの入力欄だけで、どのパスワードを入れるのかを示していない。

### 要件

プロンプトの前に、少なくとも次のことを示す。

- 今から新しく決めるパスワードであり、サーバのアカウントのパスワードではないこと。
- ブラウザのログイン画面で入力し、公開するディレクトリ（`TOP_DIR`の絶対パス）を閲覧するためのものであること。待ち受けるURLも示す。
- catscopeが終了するまでメモリ上にだけ保持されること。

表示の案（文言は決めること）：

```
Catscope will serve /path/to/top_dir at http://127.0.0.1:4567.
Choose a password for this session. You will type it on the login page in your browser.
This is not your account password. It is kept in memory only until catscope exits.
New session password:
Confirm session password:
```

- 説明とプロンプトは、今のプロンプトと同じく標準エラーに出す。
- `doc/SPEC.md`の2.5節（`Enter password:`と`Confirm password:`の記述）と4.2節（Authentication）を新しい表示に合わせる。

### 影響を受けるもの

- `main_test.go`の181行目は、`Enter password`が標準エラーに出ないことで、プロンプトより前に終了したことを確かめている。文言を変えると、この検査は何にも一致せず常に通るようになる。新しい文言に合わせて直す。
- e2eの`e2e/scripts/start-upload-server.sh`は、プロンプトの文言を待たずにパスワードを2行送るので、文言を変えても影響しない。
- #0039（パスワードの強度の条件）が入るなら、その条件もプロンプトの前の説明に示す。どちらを先に直しても、後の方で説明に条件を加える。（聞き取りで、説明の行は足さず、条件は満たさないときだけ示すと決めた。#0039の決定事項5を参照）

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Affected files: 3 (auth.go, main_test.go, doc/SPEC.md)
- Fix strategy: in-place
- Notes: 決定事項1〜4で文言と変える範囲が決まっており、`auth.go`の2行、`main_test.go`の181行目、`doc/SPEC.md`の2.5節と4.2節を直すだけで済む。e2eのスクリプトはプロンプトを待たずに2行を送るので影響しない。#0039より先に取り込む。

## Implementation Notes

### 決めるべき点

- プロンプトと説明の文言。（決定事項1と2で決めた）
- `Serving files from:`と`Listening on:`をプロンプトの前に移すか、説明の中で示すだけにして今の位置に残すか。（決定事項1で、今の位置に残すと決めた）
- ブラウザのログイン画面も合わせて改めるか（例：「catscopeを起動したときに決めたパスワードを入力してください」という説明を加える）。改める場合はPlaywrightのe2eテストも加える。（決定事項3で、改めないと決めた）

### 決定事項（2026-12-21の聞き取り）

1. **説明の形**：プロンプトの前に説明の行は足さず、プロンプトの文言だけを変えて、何のためのパスワードかを示す。`Serving files from:`と`Listening on:`は今の位置（プロンプトとアップロードの問いの後）に残す。`## Description`の要件のうち、公開するディレクトリとURLの表示、メモリ上にだけ保持されることの説明は、この決定により行わない。
2. **プロンプトの文言**：`Enter password: `を`New password for the catscope login page: `に、`Confirm password: `を`Confirm new password: `に変える。「新しく決める」ことと「ログイン画面で使う」ことを示す。サーバのアカウントのパスワードではないことは、「New」と「catscope login page」から含みで伝える。
   - `main_test.go`の181行目の`Enter password`の検査は、新しい文言（`New password for the catscope login page`）に合わせる。
   - `doc/SPEC.md`の2.5節（70行目の`Enter password:`と`Confirm password:`）と4.2節（Authentication）を新しい文言に合わせる。
3. **ログイン画面**：改めない。起動時のプロンプトだけを変える。e2eのテストは足さない。
4. **#0039の条件の表示**：#0039の強度の条件は、プロンプトの前には示さず、満たさないときだけ示す（#0039の決定事項5）。

### 実装の順序

#0039と#0040はどちらも`promptPassword`、`main_test.go`、`doc/SPEC.md`の2.5節と4.2節を変える。並べて実装すると衝突するので、小さいこの#0040を先に実装して取り込み、その上で#0039を実装する。

### 実装の手順（トリアージ）

- `auth.go`の`promptPassword`で、`Enter password: `（80行目）を`New password for the catscope login page: `に、`Confirm password: `（90行目）を`Confirm new password: `に変える。`uploadPromptText`（106行目）にならって定数にする（後で文言を変えても、テストの検査が空振りしないため）。
- `main_test.go`の181行目の検査（フラグの誤りで、プロンプトより前に終わったことを確かめる）を、新しい文言の定数で確かめるように直す。古い文言のままだと、何にも一致せず常に通るようになる。
- `TestMainExitCodes`に、正しいフラグで起動するとプロンプトが標準エラーに出て、`failed to read password`で終了コード1になる場合を足す（標準入力が端末でないので必ずそうなる）。181行目の検査が探す文言が、実際に出る文言と同じであることを確かめるため。
- `doc/SPEC.md`の2.5節（70行目）のプロンプトの記述と、4.2節（267行目、Authentication）の「prompts for a password」を新しい文言に合わせる。
- 古い文言は、ほかにコード、テスト、README、DEVELOPMENT.md、e2eのスクリプトに無い。`README.md`の81行目は「After you enter the password at startup」で、変えなくても正しい。
- `make lint`と`go test ./...`で確かめる。ログイン画面は変えないので、e2eのテストは足さない。

## Resolution

決定事項1〜4のとおり、起動時のプロンプトの文言だけを変えた。説明の行は足さず、`Serving files from:`と`Listening on:`の位置とログイン画面は変えていない。

変更したファイル：

- `auth.go`：`promptPassword`のプロンプトを定数`passwordPromptText`（`New password for the catscope login page: `）と`confirmPasswordPromptText`（`Confirm new password: `）にし、doc commentを付けた。`uploadPromptText`にならった。
- `main_test.go`：`TestMainExitCodes`の検査を、古い`Enter password`から`passwordPromptText`の末尾の`: `を除いた文字列に変えた。表に`wantPrompt`の列を足し、正しいフラグ（`--port 0`）で起動すると、標準エラーに新しいプロンプトが出て、`failed to read password`で終了コード1になる場合を加えた。子プロセスの標準入力はnull deviceで端末でないので、パスワードの読み込みはすぐ失敗し、待ち受ける前に終わる（`--port 0`は、万一待ち受けに進んでも既定のポート4567と衝突しないため）。
- `doc/SPEC.md`：2.5節のプロンプトの記述を新しい文言にした。4.2節（Authentication）に、2つのプロンプトの文言と、このパスワードは起動時に決めてブラウザのログイン画面で入力するもので、サーバのアカウントのパスワードではないことを書いた。

古い文言は、ほかにコード、テスト、README、e2eのスクリプトに無いことを`grep`で確かめた（`doc/issues/`は除く）。e2eの`e2e/scripts/start-upload-server.sh`はプロンプトを待たずにパスワードを2行送るので、影響しない。

検証：

- `make lint`：成功した。
- `go test ./...`：成功した。`go test -count=1 -v -run TestMainExitCodes ./...`で、足した`valid flags reach the password prompt`を含む5件が成功した。
- 足した検査が空振りしないことを確かめるため、`auth.go`で一時的に古い`Enter password: `を出すようにすると、足した場合が`expected the password prompt "New password for the catscope login page" in stderr`で失敗した。確かめた後に元に戻し、`make lint`と`go test -count=1 ./...`が再び成功した。
- フロントエンドは変えていないので、e2eのテストは実行していない。
