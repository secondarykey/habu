package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/status"
)

func write(t *testing.T, file, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// アプリが1つ登録してある、データのフォルダを作る。
func newData(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	data := filepath.Join(base, "habu")
	write(t, filepath.Join(base, "tools", "foo", "TODO.md"), "| | 課題 | 資料 |\n|---|---|---|\n| 🔧 | やりかけ | |\n")
	if _, err := status.AddProjects(data, []status.Project{{Cat: "Tools", Name: "foo", Dir: filepath.Join(base, "tools", "foo")}}); err != nil {
		t.Fatal(err)
	}
	return data
}

func newApp(t *testing.T, dir, data string, open func(string) error) *App {
	t.Helper()
	a, err := New(Options{Data: data, Version: "1.2.3", Open: open, Cache: filepath.Join(dir, "cache")})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRefreshIsShownNextTime(t *testing.T) {
	data, dir := newData(t), t.TempDir()
	a := newApp(t, dir, data, nil)
	if s := a.State(); s.Report != nil || s.Version != "1.2.3" {
		t.Fatalf("はじめ: %+v", s)
	}
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Apps) != 1 || r.Apps[0].Name != "Tools/foo" || r.Apps[0].Group != status.Doing {
		t.Fatalf("調べた結果: %+v", r.Apps)
	}

	// 次に開いたときは、調べる前から前の結果が出る
	s := newApp(t, dir, data, nil).State()
	if s.Report == nil || len(s.Report.Apps) != 1 || !s.Report.Generated.Equal(r.Generated) {
		t.Fatalf("次に開いたとき: %+v", s.Report)
	}
	// 別のフォルダの結果は出さない
	if s := newApp(t, dir, newData(t), nil).State(); s.Report != nil {
		t.Fatalf("別のフォルダの結果が出た: %+v", s.Report)
	}
}

// 何も登録していなくても開けて、データのフォルダは登録したときにできること
func TestFirstTime(t *testing.T) {
	data := filepath.Join(t.TempDir(), "habu")
	a := newApp(t, t.TempDir(), data, nil)
	if r, err := a.Refresh(); err != nil || r.Apps == nil || len(r.Apps) != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := a.AddProjects([]status.Project{{Cat: "Tools", Name: "foo", Dir: t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	if r, err := a.Refresh(); err != nil || len(r.Apps) != 1 {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestOpen(t *testing.T) {
	var opened string
	a := newApp(t, t.TempDir(), newData(t), func(s string) error { opened = s; return nil })
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("Tools/foo", OpenFolder); err != nil || filepath.Base(opened) != "foo" {
		t.Fatalf("%q, %v", opened, err)
	}
	for _, x := range [][2]string{{"bar", OpenFolder}, {"Tools/foo", OpenGitHub}, {"Tools/foo", "exe"}} {
		opened = ""
		if err := a.Open(x[0], x[1]); err == nil || opened != "" {
			t.Errorf("%v: 開けてしまった(%q)", x, opened)
		}
	}
}

func TestOpenTerminal(t *testing.T) {
	var opened string
	a := newApp(t, t.TempDir(), newData(t), nil)
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("Tools/foo", OpenTerminal); err == nil {
		t.Error("ターミナルが無いのに開けた")
	}
	a.opt.Terminal = func(dir string) error { opened = dir; return nil }
	if err := a.Open("Tools/foo", OpenTerminal); err != nil || filepath.Base(opened) != "foo" {
		t.Errorf("%q, %v", opened, err)
	}
}

func TestTarget(t *testing.T) {
	s := &status.AppStatus{Name: "a b", Dir: `/src/a b+c&d`, Git: &status.GitStatus{GitHub: "me/ab"}}
	for where, want := range map[string]string{
		OpenClaude: "claude://code/new?folder=%2Fsrc%2Fa%20b%2Bc%26d",
		OpenCode:   "vscode://file/src/a%20b+c&d",
		OpenGitHub: "https://github.com/me/ab",
	} {
		if got, err := target(s, where); err != nil || got != want {
			t.Errorf("%s: %q, %v", where, got, err)
		}
	}
}

func TestDetailUpdatesReport(t *testing.T) {
	data := newData(t)
	a := newApp(t, t.TempDir(), data, nil)
	before, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	dir := before.Apps[0].Dir
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	d, err := a.Detail("Tools/foo")
	if err != nil {
		t.Fatal(err)
	}
	if d.App.Git == nil || len(d.Work) != 1 || d.Work[0].Path != "TODO.md" || len(d.App.Todos) != 1 {
		t.Fatalf("%+v %+v", d.App, d.Work)
	}
	if got := a.State().Report.Apps[0]; got != d.App {
		t.Fatalf("一覧のほうが前のまま: %+v", got)
	}
	if before.Apps[0].Git != nil {
		t.Fatal("前に渡した結果を書き換えた")
	}
	if _, err := a.Detail("bar"); err == nil {
		t.Fatal("無いアプリを調べられた")
	}
}

// 版・タグ・課題は、全体を調べ直さなくても、開けば今のものになること。中にある別のアプリの分は数えないこと
func TestDetailIsCurrent(t *testing.T) {
	data := newData(t)
	foo := filepath.Join(filepath.Dir(data), "tools", "foo")
	inner := filepath.Join(foo, "inner")
	write(t, filepath.Join(foo, "version"), "0.1.0\n")
	write(t, filepath.Join(inner, "version"), "9.9.9\n")
	if _, err := status.AddProjects(data, []status.Project{{Cat: "Tools", Name: "inner", Dir: inner}}); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", "version", "TODO.md")
	git("commit", "-qm", "1")
	git("tag", "v0.1.0")
	a := newApp(t, t.TempDir(), data, nil)
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	check := func(when, version, tag string, group status.Group, todos int) {
		t.Helper()
		d, err := a.Detail("Tools/foo")
		if err != nil {
			t.Fatal(err)
		}
		s := d.App
		if len(s.Setup.Versions) != 1 || s.Setup.Versions[0].Value != version || s.Setup.Tag != tag || s.Group != group || len(s.Todos) != 1 || len(s.Todos[0].Items) != todos {
			t.Fatalf("%s: %+v %+v %+v", when, s, s.Setup, s.Todos)
		}
		if s.Agents != -1 || s.LastActivity == nil {
			t.Fatalf("%s: %+v", when, s)
		}
	}
	check("はじめ", "0.1.0", "v0.1.0", status.Doing, 1)
	write(t, filepath.Join(foo, "version"), "0.1.1\n")
	write(t, filepath.Join(foo, "TODO.md"), "| | 課題 | 資料 |\n|---|---|---|\n| ⬜ | 次 | |\n| ⬜ | その次 | |\n")
	write(t, filepath.Join(foo, ".gitignore"), "/inner/\n")
	git("add", ".")
	git("commit", "-qm", "2")
	git("tag", "v0.1.1")
	check("版を上げたあと", "0.1.1", "v0.1.1", status.Clean, 2)
}

// 欄ごとに調べ直すと、その欄だけが今のものになり、ほかの欄は前のまま残ること
func TestUpdatePart(t *testing.T) {
	data := newData(t)
	foo := filepath.Join(filepath.Dir(data), "tools", "foo")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	write(t, filepath.Join(foo, "version"), "0.1.0\n")
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-qm", "1")
	a := newApp(t, t.TempDir(), data, nil)
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	// グラフは、頼んだときだけ調べる
	if d, err := a.Detail("Tools/foo"); err != nil || d.Graph != nil || d.Work == nil || d.Push == nil {
		t.Fatalf("%+v, %v", d, err)
	}
	git("branch", "other")
	git("commit", "--allow-empty", "-qm", "2")
	git("checkout", "-q", "other")
	write(t, filepath.Join(foo, "a.txt"), "a\n")
	git("add", "a.txt")
	git("commit", "-qm", "3")
	git("tag", "v0.1.1")
	write(t, filepath.Join(foo, "version"), "0.1.1\n")
	write(t, filepath.Join(foo, "TODO.md"), "| | 課題 | 資料 |\n|---|---|---|\n| ⬜ | 次 | |\n| ⬜ | その次 | |\n")

	type look struct {
		version, tag string
		todos        int
		changes      int
		unmerged     int
		last         string
	}
	want := look{"0.1.0", "", 1, 0, 0, "1"}
	check := func(part status.Part) *status.Detail {
		t.Helper()
		d, err := a.Update("Tools/foo", part)
		if err != nil {
			t.Fatal(err)
		}
		s := d.App
		got := look{s.Setup.Versions[0].Value, s.Setup.Tag, len(s.Todos[0].Items), len(s.Git.Changes), len(s.Git.Unmerged), s.Git.LastCommit.Subject}
		if got != want {
			t.Fatalf("%s: %+v ほしいもの: %+v", part, got, want)
		}
		if a.State().Report.Apps[0] != s {
			t.Fatalf("%s: 一覧のほうが前のまま", part)
		}
		if (d.Work != nil) != (part == status.PartWork) || (d.Graph != nil) != (part == status.PartOrigin || part == status.PartGraph) || (d.Push != nil) != (part == status.PartOrigin) {
			t.Fatalf("%s: 調べた欄 %+v", part, d)
		}
		return d
	}
	check(status.PartGraph)
	want.version, want.tag = "0.1.1", "v0.1.1"
	check(status.PartSetup)
	want.todos = 2
	check(status.PartTodos)
	want.changes = 2
	if d := check(status.PartWork); len(d.Work) != 2 {
		t.Fatalf("%+v", d.Work)
	}
	want.unmerged = 1
	check(status.PartBranches)
	want.last = "3"
	if d := check(status.PartOrigin); d.App.Git.Branch != "other" {
		t.Fatalf("%+v", d.App.Git)
	}
	if _, err := a.Update("Tools/foo", "x"); err == nil {
		t.Fatal("無い欄を調べられた")
	}

	// Git をやめていたら、全部を調べ直す
	if err := os.RemoveAll(filepath.Join(foo, ".git")); err != nil {
		t.Fatal(err)
	}
	if d, err := a.Update("Tools/foo", status.PartWork); err != nil || d.App.Git != nil || d.App.Group != status.NoGit || d.Work == nil {
		t.Fatalf("%+v, %v", d, err)
	}
}

// 消してよいブランチを消すと、一覧からも除かれること。消せなかったら、一覧は変わらないこと
func TestDeleteBranch(t *testing.T) {
	data := newData(t)
	foo := filepath.Join(filepath.Dir(data), "tools", "foo")
	git := func(args ...string) string {
		t.Helper()
		args = append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-qm", "1")
	git("branch", "done")
	a := newApp(t, t.TempDir(), data, nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if m := r.Apps[0].Git.Merged; len(m) != 1 || !m[0].Safe {
		t.Fatalf("はじめ: %+v", m)
	}
	if _, err := a.DeleteBranch("Tools/foo", "main"); err == nil || a.State().Report.Apps[0] != r.Apps[0] {
		t.Fatalf("消してよくないもの: %v", err)
	}
	d, err := a.DeleteBranch("Tools/foo", "done")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.App.Git.Merged) != 0 || a.State().Report.Apps[0] != d.App || !strings.HasPrefix(git("rev-parse", "HEAD"), d.Hash) || len(d.Hash) < 7 {
		t.Fatalf("%+v %+v", d, d.App.Git.Merged)
	}
	git("branch", "done", d.Hash) // 出したハッシュで作り直せる
	if _, err := a.DeleteBranch("bar", "done"); err == nil {
		t.Fatal("無いアプリのブランチを消せた")
	}
}

// 手元の main を進めると、一覧からも遅れが消えること。進められなければ、一覧は変わらないこと
func TestUpdateMain(t *testing.T) {
	data := newData(t)
	foo := filepath.Join(filepath.Dir(data), "tools", "foo")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-qm", "1")
	git("commit", "-q", "--allow-empty", "-m", "2")
	git("remote", "add", "origin", "https://example.invalid/foo.git")
	git("update-ref", "refs/remotes/origin/main", "main")
	git("reset", "-q", "--hard", "HEAD~1")
	a := newApp(t, t.TempDir(), data, nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if m := r.Apps[0].Git.Main; m == nil || m.Behind != 1 || !m.Current {
		t.Fatalf("はじめ: %+v", m)
	}
	if _, err := a.UpdateMain("Tools/foo"); err == nil || a.State().Report.Apps[0] != r.Apps[0] {
		t.Fatalf("使っている main: %v", err)
	}
	git("switch", "-q", "-c", "features")
	s, err := a.UpdateMain("Tools/foo")
	if err != nil || s.Git.Main != nil || a.State().Report.Apps[0] != s {
		t.Fatalf("%+v, %v", s, err)
	}
}

// 今のブランチを進めると、変わった TODO.md と未コミットも調べ直すこと。進められなければ、一覧は変わらないこと
func TestUpdateCurrent(t *testing.T) {
	data := newData(t)
	foo := filepath.Join(filepath.Dir(data), "tools", "foo")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-qm", "1")
	git("switch", "-q", "-c", "features")
	write(t, filepath.Join(foo, "TODO.md"), "| | 課題 | 資料 |\n|---|---|---|\n| ⬜ | つぎ | |\n")
	git("commit", "-qam", "2")
	git("remote", "add", "origin", "https://example.invalid/foo.git")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("reset", "-q", "--hard", "HEAD~1")
	write(t, filepath.Join(foo, "memo.txt"), "作業中\n")
	a := newApp(t, t.TempDir(), data, nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if f := r.Apps[0].Git.Forward; f == nil || f.Name != "features" || f.Behind != 1 {
		t.Fatalf("はじめ: %+v", f)
	}
	if _, err := a.UpdateCurrent("Tools/foo", "main"); err == nil || a.State().Report.Apps[0] != r.Apps[0] {
		t.Fatalf("今のブランチでないもの: %v", err)
	}
	d, err := a.UpdateCurrent("Tools/foo", "features")
	if err != nil {
		t.Fatal(err)
	}
	if d.App.Git.Forward != nil || len(d.Work) != 1 || d.App.Todos[0].Items[0].Text != "つぎ" || a.State().Report.Apps[0] != d.App {
		t.Fatalf("%+v %+v", d.App, d.Work)
	}
}

// 画面から登録したアプリが、次に調べたときに出ること。外すと消え、フォルダは残ること
func TestProjects(t *testing.T) {
	data := newData(t)
	a := newApp(t, t.TempDir(), data, nil)
	dir := filepath.Join(t.TempDir(), "bar")
	write(t, filepath.Join(dir, "a.txt"), "a")
	names := func() (out []string) {
		t.Helper()
		r, err := a.Refresh()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Apps {
			out = append(out, s.Name)
		}
		return out
	}
	added, err := a.AddProjects([]status.Project{{Cat: "Docs", Name: "bar", Dir: dir}})
	if err != nil || len(added) != 1 || added[0].ID() != "Docs/bar" {
		t.Fatalf("%+v, %v", added, err)
	}
	if got := names(); !slices.Equal(got, []string{"Tools/foo", "Docs/bar"}) {
		t.Fatalf("登録したあと: %v", got)
	}
	before := a.State().Report

	// 変えたことは、調べ直す前から分かる
	m, err := a.EditProject("Docs/bar", status.Project{Cat: "tools", Name: "baz", Dir: dir, State: "休止", Memo: "覚え書き"})
	if err != nil || m.Name != "Tools/baz" || m.Report.Apps[1].Name != "Tools/baz" || m.Report.Apps[1].Category != "Tools" || m.Report.Apps[1].Memo != "覚え書き" {
		t.Fatalf("%+v, %v", m, err)
	}
	if before.Apps[1].Name != "Docs/bar" {
		t.Fatal("前に渡した結果を書き換えた")
	}
	if _, err := a.Detail("Tools/baz"); err != nil {
		t.Fatal(err)
	}
	if got := names(); len(got) != 2 || !slices.Contains(got, "Tools/baz") {
		t.Fatalf("グループを変えたあと: %v", got)
	}
	if _, err := a.EditProject("Tools/baz", status.Project{Cat: "Tools", Name: "foo", Dir: dir}); err == nil {
		t.Fatal("同じ名前にできた")
	}
	r, err := a.RemoveProject("Tools/baz")
	if err != nil || len(r.Apps) != 1 || r.Apps[0].Name != "Tools/foo" {
		t.Fatalf("%+v, %v", r, err)
	}
	if got := names(); !slices.Equal(got, []string{"Tools/foo"}) {
		t.Fatalf("外したあと: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
}

// お気に入りが、調べ直しても残り、画面に渡した結果は書き換えないこと
func TestSetFavorite(t *testing.T) {
	data, dir := newData(t), t.TempDir()
	a := newApp(t, dir, data, nil)
	before, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.SetFavorite("Tools/foo", true)
	if err != nil || !s.Favorite || s.Group != status.Doing {
		t.Fatalf("%+v, %v", s, err)
	}
	if before.Apps[0].Favorite {
		t.Error("画面に渡した結果を書き換えた")
	}
	if !a.State().Report.Apps[0].Favorite {
		t.Error("前に調べた結果に入っていない")
	}
	// そのアプリを調べ直しても、全体を調べ直しても残る
	if d, err := a.Detail("Tools/foo"); err != nil || !d.App.Favorite {
		t.Errorf("アプリを調べ直したら外れた: %+v, %v", d, err)
	}
	if r, err := a.Refresh(); err != nil || !r.Apps[0].Favorite {
		t.Errorf("全体を調べ直したら外れた: %+v, %v", r, err)
	}
	if s, err := a.SetFavorite("Tools/foo", false); err != nil || s.Favorite {
		t.Errorf("外せない: %+v, %v", s, err)
	}
	if _, err := a.SetFavorite("Tools/bar", true); err == nil {
		t.Error("登録していないものを、お気に入りにできた")
	}
}

// 並び替えたグループの順が、画面に出している結果にも、次に開いたときにも入ること
func TestMoveGroup(t *testing.T) {
	data, dir, base := newData(t), t.TempDir(), t.TempDir()
	for _, s := range []string{"bar", "baz"} {
		if err := os.Mkdir(filepath.Join(base, s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bar := status.Project{Cat: "Apps", Name: "bar", Dir: filepath.Join(base, "bar")}
	if _, err := status.AddProjects(data, []status.Project{bar, {Cat: "Apps", Name: "baz", Dir: filepath.Join(base, "baz")}}); err != nil {
		t.Fatal(err)
	}
	groups := func(r *status.Report) string {
		var out []string
		for _, x := range r.Apps {
			out = append(out, x.Category)
		}
		return strings.Join(out, " ")
	}
	a := newApp(t, dir, data, nil)
	if _, err := a.MoveGroup("Apps", "Tools"); err != nil { // まだ調べていなくてもよい
		t.Fatal(err)
	}
	before, err := a.Refresh()
	if err != nil || groups(before) != "Apps Apps Tools" {
		t.Fatalf("%v, %v", groups(before), err)
	}
	r, err := a.MoveGroup("Apps", "")
	if err != nil || groups(r) != "Tools Apps Apps" || groups(a.State().Report) != "Tools Apps Apps" {
		t.Fatalf("%v, %v", groups(r), err)
	}
	if groups(before) != "Apps Apps Tools" {
		t.Error("画面に渡した結果を書き換えた")
	}
	// 調べ直す前に閉じても、次に開いたときの初めの表示から並んでいる
	if got := groups(newApp(t, dir, data, nil).State().Report); got != "Tools Apps Apps" {
		t.Errorf("次に開いたとき: %s", got)
	}
	// 別のグループへ移したら、調べ直す前でも、その順の所に出る
	bar.Cat = "Tools"
	if e, err := a.EditProject("Apps/bar", bar); err != nil || groups(e.Report) != "Tools Tools Apps" {
		t.Errorf("%+v, %v", e, err)
	}
	if _, err := a.MoveGroup("None", ""); err == nil {
		t.Error("無いグループを動かせた")
	}
}

// 画面から足したメモが INBOX.md の最後に入り、前からある行も改行の形も残ること
func TestInbox(t *testing.T) {
	data := newData(t)
	a := newApp(t, t.TempDir(), data, nil)
	file := filepath.Join(data, status.InboxFile)
	if got, err := a.AddInbox(" 一つ目 "); err != nil || !slices.Equal(got, []string{"一つ目"}) {
		t.Fatalf("%q, %v", got, err)
	}
	write(t, file, "# INBOX\r\n\r\n- 前から")
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.AddInbox("二つ目\n続き"); err != nil || !slices.Equal(got, []string{"前から", "二つ目 続き"}) {
		t.Fatalf("%q, %v", got, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "# INBOX\r\n\r\n- 前から\r\n- 二つ目 続き\r\n" {
		t.Errorf("%q", b)
	}
	if len(r.Inbox) != 1 || len(a.State().Report.Inbox) != 2 {
		t.Errorf("前の結果 %q、今 %q", r.Inbox, a.State().Report.Inbox)
	}
	if _, err := a.AddInbox(" \n"); err == nil {
		t.Error("空のメモを足せた")
	}
}

// 画面から直した課題がファイルにも前の結果にも入り、最後の1つだけ元に戻せること
func TestEditTodo(t *testing.T) {
	data := newData(t)
	a := newApp(t, t.TempDir(), data, nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	const app = "Tools/foo"
	todo := r.Apps[0].Todos[0]
	texts := func(x *TodoEdited) (out []string) {
		for _, i := range x.App.Todos[0].Items {
			out = append(out, i.Text)
		}
		return
	}
	added, err := a.AddTodo(app, todo.File, 0, todo.Sections[0], status.TodoText{Title: "足した"})
	if err != nil || !slices.Equal(texts(added), []string{"やりかけ", "足した"}) {
		t.Fatalf("%+v, %v", added, err)
	}
	if got := a.State().Report.Apps[0].Todos[0].Items; len(got) != 2 {
		t.Errorf("前の結果に入っていない: %+v", got)
	}
	if len(todo.Items) != 1 {
		t.Error("画面に渡した結果を書き換えた")
	}
	set, err := a.SetTodo(app, todo.File, todo.Items[0].TodoRef, status.TodoEdit{TodoText: status.TodoText{Title: "変えた"}})
	if err != nil || !slices.Equal(texts(set), []string{"変えた", "足した"}) {
		t.Fatalf("%+v, %v", set, err)
	}
	if _, err := a.FinishTodo(app, todo.File, todo.Items[0].TodoRef); err == nil {
		t.Error("文が変わったあとなのに、前の課題を済みにした")
	}
	if _, err := a.UndoTodo(added.Undo); err == nil {
		t.Error("最後ではない書き換えを戻した")
	}
	back, err := a.UndoTodo(set.Undo)
	if err != nil || back.Undo != 0 || !slices.Equal(texts(back), []string{"やりかけ", "足した"}) {
		t.Fatalf("%+v, %v", back, err)
	}
	if _, err := a.UndoTodo(set.Undo); err == nil {
		t.Error("2度戻した")
	}

	// 無ければ作り、元に戻すと消える
	if err := os.Remove(todo.File); err != nil {
		t.Fatal(err)
	}
	made, err := a.CreateTodo(app, status.TodoText{Title: "初めの課題", Detail: "詳しい話"})
	if err != nil || !slices.Equal(texts(made), []string{"初めの課題"}) {
		t.Fatalf("%+v, %v", made, err)
	}
	if back, err := a.UndoTodo(made.Undo); err != nil || len(back.App.Todos) != 0 {
		t.Fatalf("%+v, %v", back, err)
	}
	if _, err := a.CreateTodo(app, status.TodoText{Title: "初めの課題", Detail: "詳しい話"}); err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(filepath.Dir(todo.File), "README.md")
	write(t, other, "| ⬜ | x |\n")
	if _, err := a.RemoveTodo(app, other, todo.Items[0].TodoRef); err == nil {
		t.Error("TODO.md ではないものを書き換えた")
	}
}

// 直した TODO.md が未コミットに出て、コミットするとその1つだけが消えること
func TestCommitTodo(t *testing.T) {
	a := newApp(t, t.TempDir(), newData(t), nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	const app = "Tools/foo"
	todo, dir := r.Apps[0].Todos[0], r.Apps[0].Dir
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "t"}, {"config", "user.email", "t@example.com"}, {"config", "commit.gpgsign", "false"}, {"add", "."}, {"commit", "-q", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	paths := func(s *status.AppStatus) (out []string) {
		for _, c := range s.Git.Changes {
			out = append(out, c.Path)
		}
		return
	}
	set, err := a.SetTodo(app, todo.File, todo.Items[0].TodoRef, status.TodoEdit{TodoText: status.TodoText{Title: "変えた"}})
	if err != nil || !slices.Equal(paths(set.App), []string{"TODO.md", "a.txt"}) {
		t.Fatalf("%+v, %v", set, err)
	}
	if _, err := a.CommitTodo(app, filepath.Join(dir, "a.txt")); err == nil {
		t.Error("TODO.md ではないものをコミットした")
	}
	done, err := a.CommitTodo(app, todo.File)
	if err != nil || !slices.Equal(paths(done.App), []string{"a.txt"}) || done.Hash == "" || done.App.Git.LastCommit.Hash != done.Hash {
		t.Fatalf("%+v, %v", done, err)
	}
	if got := paths(a.State().Report.Apps[0]); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("前の結果に入っていない: %v", got)
	}

	// 設定したメッセージでコミットする
	if _, err := a.SaveSettings(Settings{CommitMessage: "docs: 課題\n\n末尾"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FinishTodo(app, todo.File, done.App.Todos[0].Items[0].TodoRef); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CommitTodo(app, todo.File); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%B").Output(); err != nil || strings.TrimSpace(string(out)) != "docs: 課題\n\n末尾" {
		t.Errorf("%q, %v", out, err)
	}
}

// 設定が残り、言語が変わると Go で作る文も変わること。読めない設定や知らない値は既定にすること
func TestSettings(t *testing.T) {
	t.Cleanup(func() { lang.Set(lang.Japanese) })
	data, cache := newData(t), t.TempDir()
	open := func(system string) *App {
		t.Helper()
		a, err := New(Options{Data: data, Cache: cache, Language: system, Terminal: func(string) error { return nil }})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	want := func(a *App, s Settings, language, terminal string) {
		t.Helper()
		if st := a.State(); !reflect.DeepEqual(st.Settings, s) || st.Language != language || st.Terminal != terminal {
			t.Fatalf("%+v", st)
		}
	}
	def := defaultOpeners()
	a := open("en")
	want(a, Settings{System, System, def, ""}, "en", "Terminal")
	if err := a.Open("no", OpenFolder); err == nil || err.Error() != "Project not found: no" {
		t.Fatal(err)
	}

	if st, err := a.SaveSettings(Settings{"ja", "light", nil, " docs: 課題\n\n末尾\n"}); err != nil || st.Language != "ja" || st.Terminal != "ターミナル" {
		t.Fatalf("%+v, %v", st, err)
	}
	want(open("en"), Settings{"ja", "light", def, "docs: 課題\n\n末尾"}, "ja", "ターミナル")

	if _, err := a.SaveSettings(Settings{"fr", "", nil, " \n"}); err != nil {
		t.Fatal(err)
	}
	want(open("ja"), Settings{System, System, def, ""}, "ja", "ターミナル")

	write(t, filepath.Join(data, SettingsFile), "{")
	want(open("en"), Settings{System, System, def, ""}, "en", "Terminal")
}

// 取得の途中でもう一度頼んで、どちらも失敗しても、前に取得した記録が残ること
func TestFetchTogether(t *testing.T) {
	data := newData(t)
	base := filepath.Dir(data)
	foo, origin := filepath.Join(base, "tools", "foo"), filepath.Join(base, "origin.git")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", foo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "--bare", "-b", "main", origin)
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "1")
	git("remote", "add", "origin", origin)
	git("push", "-q", "origin", "main")
	a := newApp(t, t.TempDir(), data, nil)
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	if err := a.FetchQuiet("Tools/foo"); err != nil {
		t.Fatal(err)
	}
	git("config", "remote.origin.uploadpack", "sleep 1; false")
	errs := make(chan error)
	for range 2 {
		go func() { errs <- a.FetchQuiet("Tools/foo") }()
		time.Sleep(500 * time.Millisecond) // 1つ目が始まってから
	}
	for range 2 {
		if err := <-errs; err == nil {
			t.Error("取得できたことになっている")
		}
	}
	if d, err := a.Update("Tools/foo", status.PartOrigin); err != nil || d.App.Git.FetchedAt == nil {
		t.Errorf("取得した記録が無くなった: %v", err)
	}
}
