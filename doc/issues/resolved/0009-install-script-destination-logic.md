---
title: インストールスクリプトのインストール先決定ロジックをXDGとroot実行に対応させる
type: enhancement
priority: medium
status: resolved
created: 2026-04-17
updated: 2026-04-18
---

## Description

インストールスクリプトを改修し、インストール先を次の優先順位で決定する。

1. **環境変数`CATSCOPE_INSTALL_DIR`**：設定されていれば、他の条件にかかわらず常にここへインストールする。
2. **root実行**：`/usr/local/bin`にインストールする。
3. **非rootでXDG環境変数あり**：`XDG_*`変数（例：`XDG_BIN_HOME`）が設定されていれば、[XDG Base Directory Specification](https://specifications.freedesktop.org/basedir/latest/)に従って適切なインストール先を決める（正確な意味は仕様を読んで確定する必要がある。背景を参照）。
4. **非rootのフォールバック**：`~/bin/`にインストールする。

インストール後、スクリプトは次を行う。

- インストールした`catscope`バイナリの絶対パスを表示する。
- インストール先ディレクトリがユーザーの`$PATH`に含まれているか確認する。
- `$PATH`に含まれていなければ、追加を促す警告メッセージを表示する。

### 背景

現在のインストールスクリプトは、実行コンテキスト（rootか非rootか）を考慮せず、XDGの慣習にも従っていない。この改善により、インストールスクリプトがより堅牢で標準に沿ったものになる。

設計上必要な検討事項は次のとおりである。

- **XDG仕様の確認**：XDG Base Directory Specificationが主に定義するのは設定、データ、キャッシュ、状態のディレクトリであり、実行ファイルのディレクトリは対象外である。ただし`XDG_BIN_HOME`は提案段階（ドラフト）の追加項目で、既定値は`$HOME/.local/bin`である。XDG変数が設定されている場合にバイナリを置く正しいディレクトリを確定するため、仕様の確認が必要である。`$HOME/.local/bin`は、ほとんどのLinuxディストリビューションで事実上の標準になっている。
- **rootの判定**：`id -u`または`$EUID`でrootかどうかを調べる。
- **PATHの確認**：インストール後、インストールしたバイナリの絶対パスを求め、それを含むディレクトリが`$PATH`にあるか確かめる。なければ次のような警告を出す：`WARNING: <dir> is not in your PATH. Add it to use catscope from anywhere.`

## Triage

- Complexity: low
- Mechanical fix: yes
- Requires user decision: no
- Notes: 設計上の判断はすべて確定している。現在の`scripts/install.sh`は、すでに`CATSCOPE_INSTALL_DIR`（未設定なら`$HOME/bin`にフォールバック）を扱い、インストール先のパスを表示し、PATHの確認も行っている。変更内容は、5行目の1行`INSTALL_DIR="${CATSCOPE_INSTALL_DIR:-$HOME/bin}"`を、4分岐のif/elifに置き換えることである。（1）`CATSCOPE_INSTALL_DIR`が設定されていればそれを使う、（2）`id -u`が0なら`/usr/local/bin`、（3）`$XDG_BIN_HOME`が設定されていればそれ、（4）それ以外は`$HOME/bin`。既存のPATH確認部分（42〜45行目）も、現在の穏やかな「Note:」の文言から「WARNING:」接頭辞に改める。新規ファイルも設計上の変更もなく、曖昧さはない。（2026-04-18時点のトリアージ）

## Implementation Notes

現在のインストールスクリプト（`scripts/install.sh`）は、`CATSCOPE_INSTALL_DIR`を使い、未設定なら`$HOME/bin`にフォールバックする。root判定とXDG対応はない。

### 決定事項

1. **`XDG_BIN_HOME`の扱い**：明示的に設定されている場合だけ使う。`$HOME/.local/bin`へのフォールバックはしない。
2. **rootの判定方法**：`id -u`（POSIXで移植可能）。
3. **優先順位**：記載のとおり。`CATSCOPE_INSTALL_DIR`→root（`/usr/local/bin`）→`XDG_BIN_HOME`（設定時）→`~/bin`

## Resolution

`scripts/install.sh`で、1行の`CATSCOPE_INSTALL_DIR`フォールバックを4段階の優先順位に置き換えた。（1）`CATSCOPE_INSTALL_DIR`が設定されていればそれ、（2）root（`id -u`が0）なら`/usr/local/bin`、（3）`$XDG_BIN_HOME`が設定されていればそれ、（4）それ以外は`$HOME/bin`。PATH確認のメッセージの接頭辞を「Note:」から「WARNING:」に変更した。
