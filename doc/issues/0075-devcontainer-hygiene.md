---
title: 開発コンテナのGoがgo.modより古く、インストーラの固定と検証がなく、エージェントの権限が広い
type: chore
priority: low
status: open
created: 2026-12-21
updated: 2026-12-21
---

## Description

### 背景

2026-12-21に実施したリポジトリ全体のコード品質・セキュリティレビュー（レビュアーはClaude Fableのサブエージェント。各自がコミット911abb1から作ったコピーで所見を再現した）で見つかった。対象領域：開発コンテナ（`.devcontainer/Dockerfile`、`.devcontainer/devcontainer.json`、`DEVELOPMENT.md`、`Makefile`）。ファイルの内容からの判断で、イメージはビルドしていない。

### 問題

1. Goのバージョン：Dockerfile（1行目、64〜68行目付近）はGo 1.23.6を入れるが、`go.mod`は1.25.0を要求する。そのため、ビルドのたびにツールチェーンの自動ダウンロードに依存し、オフラインや`GOTOOLCHAIN=local`では失敗する。CLAUDE.mdはDockerfileを同期するよう求めている（#0025はCLAUDE.mdの記述だけを扱う）。
2. 固定と検証がない：Goのtarballはチェックサムなしで`tar`に渡される。`curl | bash`（nodesource）と`curl | sh`（aka.ms/apm-unix）がrootで実行される（71〜74、77、96、99、102、142行目付近）。`npm install -g @anthropic-ai/claude-code`と`npx playwright install-deps/install chromium`はバージョンが固定されず、イメージ内のPlaywrightのブラウザは最新で、`e2e/package-lock.json`にロックされた1.58.2ではない（おそらく、再インストールするまで「browser not found」になる）。npmの堅牢化の設定行（`ignore-scripts`、`min-release-age`）は、それが守るはずのグローバルインストールの後に書かれている。ベースイメージ`ubuntu:24.04`はダイジェストで固定されていない。aptのミラーは平文のhttp（署名されており、許容範囲）。
3. 権限：`devcontainer.json`の21〜22行目、32〜43行目が、Claude Codeを`bypassPermissions`にし、`--network=host`、パスワードなしのsudo、ホストのghトークンのディレクトリ、SSHエージェントのソケット、`~/.claude`の資格情報のコピーと併用している。コンテナ内のエージェントや依存パッケージのスクリプトは、ホストのネットワークと、ユーザのGitHub/SSHのアイデンティティを使える。
4. ドキュメントの不一致：`DEVELOPMENT.md`は`etc/devcontainer-settings.json`が`.claude/settings.json`としてマウントされると述べるが、`devcontainer.json`は`.claude/settings.local.json`としてマウントする。
5. `make test-e2e`が`npm ci`ではなく`npm install`を使う。

### 再現と根拠

ファイルの読み取りのみ（likely）。イメージのビルドはしていない。

### 影響

再現できない、一部検証できない開発イメージ。侵害されたパッケージの影響範囲が大きい。

### 直し方の案

- `GO_VERSION`を`go.mod`に合わせ、sha256を検証する。Playwrightをロックファイルに合わせて固定する（`npx playwright@1.58.2 ...`）。npmの堅牢化の設定を、npmのインストールより前に移す。
- `bypassPermissions`を、ホストのネットワークと資格情報とともに使うことを見直す。ドキュメントを直す。`npm ci`を使う。

### 関連

- 関連ファイル：`.devcontainer/Dockerfile`、`.devcontainer/devcontainer.json`、`DEVELOPMENT.md`、`Makefile`、`e2e/package-lock.json`
- 関連チケット：#0025（`go.mod`のGoバージョンとCLAUDE.mdの記載）、#0030（`.claude/settings.json`のdenyルール）、#0057
- 所見の記録：frontbuild-15。`/tmp/claude-326/s/306250394864/scratchpad/fullreview/findings/frontbuild.md`（一時ディレクトリにあるため、このチケットだけで読めるようにしてある）
