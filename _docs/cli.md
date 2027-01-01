# コマンドで見る(habu-cli)

画面と同じ内容を、`habu-cli` でも出せる。どのフォルダで動かしてもよく、AI エージェントやほかの道具から呼ぶのにも使う。`todo create` のほかは読むだけで、何も書き換えない。

```
go install github.com/secondarykey/habu/_cmd/habu-cli@latest
```

手元から入れるときは、リポジトリの直下で `go install ./_cmd/habu-cli`。`_cmd/build.go install` と `deploy` も、画面と一緒に `go install` で入れる(`GOBIN`、無ければ `GOPATH` の `bin`。`DEPLOY_DEST` には写さない)。`dist` で作る zip には、`habu.exe` と一緒に入る。

```
habu-cli status                  # 残っているものがあるアプリだけを画面に出す
habu-cli status --json           # 全アプリを JSON で出す(AI やほかの道具が読む形)
habu-cli status --json editor    # アプリを選ぶ(game/editor でも、名前だけでもよい)
habu-cli todo create             # 今いるフォルダに TODO.md のひな形を作り、git add する
```

`habu-cli todo create` は、画面から最初の課題を足したときと同じ TODO.md を、課題の無い形で作り、`git add` する(コミットはしない)。habu に登録していないフォルダでもよく、登録はしない。もう TODO.md があれば何も書かない。

`habu-cli rules` は、AI エージェントが登録したものを横断して扱うときの決まり([rules.md](../_cmd/habu-cli/rules.md))を出す。`TODO.md` の書き方もここにある。自分の決まりは、エージェントを動かすフォルダの `RULES.md` に書くと、そちらが優先される。

アプリは `group` で分ける。

| group | 意味 |
|---|---|
| `doing` | 作業途中。🔧 の課題があるか、30 日以内に動いていて、未コミット・取り込んでいない枝・worktree の残りがある |
| `push` | push 待ち。途中のものは無く、origin に無いコミットがある |
| `stale` | 放置中。30 日より長く動いていないのに、未コミット・未push・取り込んでいない枝がある |
| `clean` | 残っているものは無い |
| `noGit` | Git で管理していない |
| `error` | フォルダが見つからないか、Git の状態を調べられなかった(理由は `error`。フォルダが見つからないときは `missing` が `true`) |

- `git.main` は、手元の `main` が `origin/main` より古いときだけ入る(古くなければ `null`)。`behind` は遅れているコミットの数
- `git.forward` は、今のブランチに自分だけのコミットが無く、`git merge --ff-only` で `origin/main` まで進められるときだけ入る(ほかは `null`)。`merges` は `behind` のうちのマージの数
- `git.merged` は取り込み済みのブランチ。`safe` なら `git branch -d` で消してよく、失われるコミットは無い。`in` は入っているブランチ
- `git.unpushed` は origin のどのブランチにも無いコミットの数。`git.ahead` は `git.upstream` より先のコミットの数
- origin とは、最後に取得した時点(`git.fetchedAt`)の情報で比べる。`habu-cli` は `git fetch` しない(画面の「origin をまとめて取得」か、「ブランチ」の更新ボタンでする)
- 最後に動いた日は、コミットと、未コミットのファイルの更新日の新しいほう。`TODO.md` の更新日は数えない(habu から課題を足しただけのアプリが作業中に見えるため)
- リモートの URL に書いてあるトークンやパスワードは出さない(画面も同じ)

項目の一覧は `status/report.go` の `Report`。Go からは `github.com/secondarykey/habu/status` を使う。
