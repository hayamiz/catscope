---
title: 起動時のパスワードの入力で、何のためのパスワードかを示す
type: enhancement
priority: medium
status: open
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
- #0039（パスワードの強度の条件）が入るなら、その条件もプロンプトの前の説明に示す。どちらを先に直しても、後の方で説明に条件を加える。

## Implementation Notes

### 決めるべき点

- プロンプトと説明の文言。
- `Serving files from:`と`Listening on:`をプロンプトの前に移すか、説明の中で示すだけにして今の位置に残すか。
- ブラウザのログイン画面も合わせて改めるか（例：「catscopeを起動したときに決めたパスワードを入力してください」という説明を加える）。改める場合はPlaywrightのe2eテストも加える。
