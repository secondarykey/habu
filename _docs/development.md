# 開発

## ビルド

```
cd _cmd/habu
wails3 build                         # bin/habu.exe を作る
wails3 dev                           # 直しながら動かす

go run ./_cmd/build.go install       # リポジトリの直下で。habu.exe は _cmd/local.env の DEPLOY_DEST へ、habu-cli は go install で入れる
```

要るもの: Go・Node.js・`wails3`(`_cmd/habu/go.mod` と同じ版)。版上げなどは `_cmd/build.go` の先頭を見る。

## 中身

- `status/` — 状態を調べるパッケージ。画面もコマンドもここの結果から作る
  - `status.go` — 登録したものを見て回る(`Load`)
  - `projects.go`・`find.go` — `projects.json` の読み書きと、まだ登録していないリポジトリ探し
  - `nested.go` — アプリの中の別のリポジトリを探す
  - `scan.go`・`git.go`・`todo.go`・`setup.go` — 1つのアプリを調べる
  - `todoedit.go` — `TODO.md` の課題を1つだけ書き換える
  - `todocommit.go` — `TODO.md` だけをコミットする
  - `doc.go` — README などの Markdown と、そこに出る画像を読む
  - `docs.go` — アプリの中の Markdown を探す
  - `news.go` — タグから今までに入った変更
  - `merged.go` — 取り込み済みのブランチを、消してよいか。消してよいものを消す
  - `mainbranch.go` — 手元の `main` が `origin/main` より古いか。古ければ進める
  - `forward.go` — 今のブランチを、`origin/main` までそのまま(fast-forward で)進められるか。進められれば進める
  - `report.go` — 調べた結果(`Report`)
  - `detail.go`・`graph.go` — 1つのアプリの詳しい中身(変更したファイル・diff・コミットのグラフ)。画面だけが使う
- `api/` — 画面が呼ぶ処理(登録・調べ直す・詳しい中身・開く・設定)。Wails には依存しない
  - `opener.go` — 設定で変えられる「開く」ボタン。プログラムを動かすのは `_cmd/habu/open_windows.go` の `runProgram`、アイコンを取り出すのは `icon_windows.go`
  - `command.go` — プロジェクトごとのコマンドを動かし、出力を読む
- `runs/` — コマンドを窓を出さずに動かし、出力と成否をファイルに残す。途中で habu が終了しても続くように、出力も終了コードも、動かした側(`cmd.exe`)がファイルに書く。Wails には依存しない
- `lang/` — Go で作って画面に出す文(エラーの理由など)の言語を選ぶ。画面の決まった文は `_cmd/habu/frontend/src/text.ts` に、日本語と英語で並べてある
- `log/` — ログ([wenteasy/log](https://github.com/wenteasy/log) が土台)。ログはどこからもここの関数で出す。出口は画面の `main.go` が決める
- `_cmd/habu/` — 画面。画面・タイトルバー・exe のプロパティに出す名前は「Habu」、ID(exe・モジュール・データのフォルダ・`UniqueID`)は `habu`。`go.mod` は別で、`main.go` は Wails につなぐだけ。画面の中身は `frontend/src/`。Markdown は `markdown.ts` で HTML にする([marked](https://github.com/markedjs/marked) で変換し、[DOMPurify](https://github.com/cure53/DOMPurify) で害のあるものを除く)
- `_cmd/build.go` — 画面の版上げ・ビルド・インストール
- `_cmd/habu-cli/` — コマンド。`rules.md` は `habu-cli rules` で出す決まり。`_` で始まるフォルダは `./...` に入らないので、テストは `go test ./... ./_cmd/habu-cli`
- `commands/` — Claude Code のコマンドの元(`/do` `/todo` `/triage` `/habu`)。`habu-cli` があればどのフォルダでも動くので、使うところの `.claude/commands/` へ写す。どのフォルダでも使うものは、`~/.claude/skills/<名前>/SKILL.md` として写す(`.claude/` は Git に入れない)
