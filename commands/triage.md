---
description: INBOX.md のメモを各アプリの TODO.md へ振り分ける
---

まず、このフォルダ(habu)の RULES.md(全体の決まり)を読み、それに従う。

1. `%APPDATA%\habu\INBOX.md` を読み、`- ` の行を1件ずつ見て、どのアプリの課題かを `go run . status --json` の一覧と各アプリの README / AGENTS.md から判断する
2. 振り分け案を表(メモ / 行き先のアプリ / TODO に書く一言)で示し、確かめてもらう。行き先が分からないもの・新しいアプリの種になりそうなものはそう書く
3. 了承されたものだけ、各アプリの TODO.md の形式に合わせて足し、INBOX.md からその行を消す(残すものはそのまま)。足した行と番号を報告する

$ARGUMENTS
