// habu-cli は、habu の画面と同じ内容をコマンドで出す。どのフォルダで動かしてもよい。
//
//	habu-cli status                    作業中のものを画面に出す
//	habu-cli status --json [名前...]   status.Report を JSON で出す
//	habu-cli todo create               今いるフォルダに TODO.md のひな形を作り、git add する
//	habu-cli rules                     AI エージェントが従う共通の決まりを出す
//	habu-cli version                   版を出す
//
// 登録したもの(projects.json)と INBOX.md は、画面と同じデータのフォルダから読む。
// 書き込むのは todo create だけで、もうある TODO.md は書き換えない。
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/secondarykey/habu/status"
)

// version は _cmd/build.go が埋め込む版。build.go を通さずに go install で入れたときは空
var version string

// rules は commands/ のコマンドが読む決まり。コマンドをどこに写しても読めるように、ここに入れておく
//
//go:embed rules.md
var rules string

const usage = `使い方: habu-cli <コマンド>

  status [--json] [名前...]   登録したものの今の状態を出す(名前は グループ/名前 か、名前だけ)
  todo create                 今いるフォルダに TODO.md のひな形を作り、git add する(もうあれば何もしない)
  rules                       AI エージェントが従う共通の決まりを出す
  version                     版を出す
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "todo":
		return runTodo(args[1:], stdout, stderr)
	case "rules":
		fmt.Fprint(stdout, rules)
		return 0
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, displayVersion())
		return 0
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "":
	default:
		fmt.Fprintf(stderr, "知らないコマンドです: %s\n", cmd)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// runTodo は、今いるフォルダに TODO.md を作る。habu に登録していないフォルダでもよく、登録はしない。
func runTodo(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "create" {
		fmt.Fprintln(stderr, "使い方: habu-cli todo create")
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	c, err := status.CreateEmptyTodo(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "作りました:", c.File)
	switch {
	case c.Added:
		fmt.Fprintln(stdout, "git add もしました(コミットはしていません)")
	case c.Note != "":
		fmt.Fprintln(stdout, c.Note)
	}
	return 0
}

func displayVersion() string {
	if version != "" {
		return version
	}
	if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" {
		return b.Main.Version
	}
	return "(devel)"
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "JSON で出す")
	data := fs.String("data", "", "登録したもの(projects.json)と INBOX.md のあるフォルダ(既定: 画面と同じ)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "使い方: habu-cli status [--json] [名前...]")
		fs.PrintDefaults()
	}
	// アプリ名の後ろに書いた引数(status notes --json)も読む
	var names []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		names = append(names, fs.Arg(0))
		rest = fs.Args()[1:]
	}

	fail := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 1
	}
	dir, err := *data, error(nil)
	if dir == "" {
		if dir, err = status.DefaultData(); err != nil {
			return fail(err)
		}
	}
	apps, err := status.Load(dir)
	if err != nil {
		return fail(err)
	}
	found := status.Unregistered(apps) // 選ぶ前の全部と比べる
	if apps, err = pick(apps, names); err != nil {
		return fail(err)
	}
	r := status.NewReport(dir, apps)
	r.Found = found
	if *asJSON {
		for _, a := range r.Apps {
			for i := range a.Todos {
				a.Todos[i].Done = nil // 溜まっていくので、これからすることを調べるのには出さない
			}
		}
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			return fail(err)
		}
		return 0
	}
	printStatus(stdout, r, len(names) > 0)
	return 0
}

// pick は names のアプリだけを残す。Projects/notes は notes だけでも指せる。names が空なら全部。
func pick(apps []*status.App, names []string) ([]*status.App, error) {
	if len(names) == 0 {
		return apps, nil
	}
	keep := map[*status.App]bool{}
	for _, n := range names {
		found := false
		for _, short := range []bool{false, true} { // そのままの名前が無いときだけ、最後の部分で探す
			for _, a := range apps {
				name := a.Name
				if short {
					name = name[strings.LastIndex(name, "/")+1:]
				}
				if strings.EqualFold(name, n) {
					keep[a], found = true, true
				}
			}
			if found {
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("アプリが見つかりません: %s", n)
		}
	}
	var out []*status.App
	for _, a := range apps {
		if keep[a] {
			out = append(out, a)
		}
	}
	return out, nil
}

// printStatus は人が読む形で出す。ふだんは残っているものがあるアプリだけ、all なら全部。
func printStatus(w io.Writer, r *status.Report, all bool) {
	groups := []struct {
		g    status.Group
		name string
	}{
		{status.Error, "調査失敗"},
		{status.Doing, "作業途中"},
		{status.Push, "push 待ち"},
		{status.Stale, fmt.Sprintf("放置中(%d 日より長く動いていない)", status.StaleDays)},
	}
	if all {
		groups = append(groups, []struct {
			g    status.Group
			name string
		}{{status.Clean, "残っているものは無い"}, {status.NoGit, "Git 管理外"}}...)
	}
	shown := false
	for _, g := range groups {
		var xs []*status.AppStatus
		for _, a := range r.Apps {
			if a.Group == g.g {
				xs = append(xs, a)
			}
		}
		if len(xs) == 0 {
			continue
		}
		shown = true
		fmt.Fprintf(w, "%s(%d)\n", g.name, len(xs))
		for _, a := range xs {
			printApp(w, a)
		}
		fmt.Fprintln(w)
	}
	if !shown {
		fmt.Fprint(w, "作業中のものはありません\n\n")
	}
	if len(r.Found) > 0 && !all {
		fmt.Fprintf(w, "未登録のリポジトリ(%d)\n", len(r.Found))
		for _, f := range r.Found {
			fmt.Fprintf(w, "  %s\n", f.Dir)
		}
		fmt.Fprintln(w)
	}
	if len(r.Inbox) > 0 {
		fmt.Fprintf(w, "INBOX(%d)\n", len(r.Inbox))
		for _, x := range r.Inbox {
			fmt.Fprintf(w, "  %s\n", status.Clip(x, 80))
		}
	}
}

func printApp(w io.Writer, a *status.AppStatus) {
	head := []string{a.Name}
	if a.Git != nil {
		if a.Git.Branch != "" {
			head = append(head, a.Git.Branch)
		}
		if a.Git.Unpushed != nil && *a.Git.Unpushed > 0 {
			head = append(head, fmt.Sprintf("未push %d", *a.Git.Unpushed))
		}
	}
	if a.LastActivity != nil {
		head = append(head, a.LastActivity.Format("2006-01-02"))
	}
	fmt.Fprintf(w, "  %s\n", strings.Join(head, "  "))
	if a.Error != "" {
		fmt.Fprintf(w, "    %s\n", a.Error)
	}
	for _, it := range a.DoingItems() {
		fmt.Fprintf(w, "    作業中      %d. %s\n", it.Number, status.Clip(it.Text, 70))
	}
	if a.Git == nil {
		return
	}
	if n := len(a.Git.Changes); n > 0 {
		var ps []string
		for _, c := range a.Git.Changes {
			ps = append(ps, c.Path)
		}
		fmt.Fprintf(w, "    未コミット  %d 件: %s\n", n, joinMax(ps, "、", 3))
	}
	for _, b := range a.Git.Unmerged {
		fmt.Fprintf(w, "    取り込み前  %s に %d コミット\n", b.Name, b.Commits)
	}
	for _, t := range a.Git.Worktrees {
		if t.Changes > 0 {
			fmt.Fprintf(w, "    worktree    %s に未コミット %d 件\n", filepath.Base(t.Path), t.Changes)
		}
		if t.LooseCommits > 0 {
			fmt.Fprintf(w, "    worktree    %s に、どのブランチにも無いコミット %d 個\n", filepath.Base(t.Path), t.LooseCommits)
		}
	}
}

func joinMax(xs []string, sep string, n int) string {
	if len(xs) > n {
		return strings.Join(xs[:n], sep) + fmt.Sprintf(" ほか %d", len(xs)-n)
	}
	return strings.Join(xs, sep)
}
