package status

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

// gitAt は dir で git を動かす。コミットの時刻は testNow から days 日前にする。
func gitAt(t *testing.T, dir string, days int, args ...string) string {
	t.Helper()
	at := testNow.AddDate(0, 0, -days).Format(time.RFC3339)
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func commit(t *testing.T, dir string, days int, file, body string) {
	t.Helper()
	write(t, filepath.Join(dir, file), body)
	gitAt(t, dir, days, "add", "-A")
	gitAt(t, dir, days, "commit", "-q", "-m", file)
}

// newApp は base の origin.git に push 済みのコミットを1つ持つリポジトリ base/name を作る。
func newApp(t *testing.T, base, name string, days int) string {
	t.Helper()
	origin, dir := filepath.Join(base, name+"-origin.git"), filepath.Join(base, name)
	gitAt(t, base, 0, "init", "-q", "--bare", "-b", "main", origin)
	gitAt(t, base, 0, "init", "-q", "-b", "main", dir)
	commit(t, dir, days, "a.txt", "a\n")
	gitAt(t, dir, days, "remote", "add", "origin", origin)
	gitAt(t, dir, days, "push", "-q", "-u", "origin", "main")
	return dir
}

func reportOf(t *testing.T, dir string) *AppStatus {
	t.Helper()
	a := &App{Name: filepath.Base(dir), Dir: dir}
	scan(a)
	return newReport(t.TempDir(), []*App{a}, testNow).Apps[0]
}

func TestReportGroups(t *testing.T) {
	base := t.TempDir()
	old := func(p string) {
		at := testNow.AddDate(0, 0, -90)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, dir string, want Group) *AppStatus {
		t.Helper()
		s := reportOf(t, dir)
		if s.Group != want {
			t.Errorf("%s: %s(%s)、ほしいのは %s", what, s.Group, s.Error, want)
		}
		return s
	}

	clean := newApp(t, base, "clean", 1)
	check("push 済み", clean, Clean)

	push := newApp(t, base, "push", 3)
	commit(t, push, 1, "b.txt", "b\n")
	s := check("未push だけ", push, Push)
	if *s.Git.Unpushed != 1 || s.Git.Ahead != 1 || s.Git.Upstream != "origin/main" {
		t.Errorf("未push: %d、%+v", *s.Git.Unpushed, s.Git)
	}
	// 別の名前で origin にあれば、main より先でも失われない
	gitAt(t, push, 0, "push", "-q", "origin", "main:backup")
	s = check("別の名前で push 済み", push, Clean)
	if *s.Git.Unpushed != 0 || s.Git.Ahead != 1 {
		t.Errorf("別の名前で push 済み: unpushed %d ahead %d", *s.Git.Unpushed, s.Git.Ahead)
	}

	dirty := newApp(t, base, "dirty", 60)
	write(t, filepath.Join(dirty, "a.txt"), "変えた\n")
	old(filepath.Join(dirty, "a.txt"))
	check("古い未コミット", dirty, Stale)
	write(t, filepath.Join(dirty, "TODO.md"), "# TODO\n")
	check("TODO.md を足しただけ", dirty, Stale)
	at := testNow.AddDate(0, 0, -1)
	os.Chtimes(filepath.Join(dirty, "a.txt"), at, at)
	s = check("コミットは古いが、きのう書き換えた", dirty, Doing)
	if !s.LastActivity.Equal(at) {
		t.Errorf("最後に動いた時刻: %v", s.LastActivity)
	}

	todo := newApp(t, base, "todo", 90)
	commit(t, todo, 90, "TODO.md", "| | 課題 |\n|---|---|\n| ⬜ | あと |\n| 🔧 | **途中** |\n")
	s = check("🔧 がある", todo, Doing)
	if it := s.DoingItems(); len(it) != 1 || it[0].Number != 2 || it[0].Text != "途中" {
		t.Errorf("🔧: %+v", it)
	}

	plain := filepath.Join(base, "plain")
	write(t, filepath.Join(plain, "a.txt"), "a\n")
	check("Git でない", plain, NoGit)

	empty := filepath.Join(base, "empty")
	initRepo(t, empty)
	check("コミットの無いリポジトリ", empty, Clean)

	broken := filepath.Join(base, "broken")
	write(t, filepath.Join(broken, ".git"), "gitdir: nowhere\n")
	if s := check("壊れたリポジトリ", broken, Error); s.Error == "" {
		t.Error("理由が無い")
	}
}

func TestReportBranches(t *testing.T) {
	dir := newApp(t, t.TempDir(), "app", 10)
	// 取り込んでいない枝
	gitAt(t, dir, 5, "switch", "-q", "-c", "claude/x")
	commit(t, dir, 5, "x1.txt", "1\n")
	commit(t, dir, 4, "x2.txt", "2\n")
	// 同じ中身が別のコミットとして入った枝
	gitAt(t, dir, 5, "switch", "-q", "-c", "picked", "main")
	commit(t, dir, 5, "p.txt", "p\n")
	gitAt(t, dir, 5, "switch", "-q", "main")
	commit(t, dir, 4, "m.txt", "m\n")
	gitAt(t, dir, 3, "cherry-pick", "picked")
	// 取り込み済みの枝
	gitAt(t, dir, 3, "branch", "merged")

	s := reportOf(t, dir)
	if u := s.Git.Unmerged; len(u) != 1 || u[0].Name != "claude/x" || u[0].Commits != 2 || u[0].Last.Subject != "x2.txt" {
		t.Errorf("取り込んでいない枝: %+v", u)
	}
	if s.Group != Doing {
		t.Errorf("分け方: %s", s.Group)
	}
	wantMerged(t, s, "merged 消してよい main と同じ origin/main には無い", "picked 要確認 main に同じ変更(1 コミット、マージ 0) main に無いので断られる")
}

// 取り込み済みのブランチを、1つずつの文字にして比べる
func wantMerged(t *testing.T, s *AppStatus, want ...string) {
	t.Helper()
	got := []string{}
	for _, m := range s.Git.Merged {
		x := m.Name + " 要確認 " + m.In
		if m.Safe {
			x = m.Name + " 消してよい " + m.In
		}
		switch {
		case m.Commits > 0:
			x += fmt.Sprintf(" に同じ変更(%d コミット、マージ %d)", m.Commits, m.Merges)
		case m.Same:
			x += " と同じ"
		default:
			x += " の前"
		}
		if m.NotIn != "" {
			x += " " + m.NotIn + " には無い"
		}
		if m.Refused != "" {
			x += " " + m.Refused + " に無いので断られる"
		}
		if m.Worktree != "" {
			x += fmt.Sprintf(" worktree %s(無い %v)", m.Worktree, m.WorktreeMissing)
		}
		got = append(got, x)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("取り込み済み:\n%s\nほしいもの:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// git branch -d と同じ答えになっているか
	for _, m := range s.Git.Merged {
		_, err := git(s.Dir, "branch", "-d", m.Name)
		if ok := m.Refused == "" && m.Worktree == ""; ok != (err == nil) {
			t.Errorf("%s: git branch -d で消せるか %v、実際は %v", m.Name, ok, err)
		}
	}
}

func TestMergedBranches(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "branch", "old", "main~1")
	gitAt(t, dir, 1, "branch", "tracked", "main~1")
	gitAt(t, dir, 1, "push", "-q", "-u", "origin", "tracked")
	gitAt(t, dir, 1, "update-ref", "refs/heads/tracked", "main") // push したあとに進めた
	gitAt(t, dir, 1, "branch", "used", "main")
	gitAt(t, dir, 1, "worktree", "add", "-q", filepath.Join(filepath.Dir(dir), "tree"), "used")
	gitAt(t, dir, 1, "branch", "lost", "main")
	gitAt(t, dir, 1, "worktree", "add", "-q", filepath.Join(filepath.Dir(dir), "gone"), "lost")
	if err := os.RemoveAll(filepath.Join(filepath.Dir(dir), "gone")); err != nil {
		t.Fatal(err)
	}
	// push していない main にだけ入っている
	commits(t, dir, "m4")
	gitAt(t, dir, 1, "branch", "local")
	commits(t, dir, "m5")
	wantMerged(t, reportOf(t, dir),
		"local 消してよい main の前 origin/main には無い",
		"lost 要確認 origin/main と同じ worktree gone(無い true)",
		"old 消してよい origin/main の前",
		"tracked 要確認 origin/main と同じ origin/tracked に無いので断られる",
		"used 要確認 origin/main と同じ worktree tree(無い false)")

	// 今のブランチにだけ入っている・main にだけ入っている
	gitAt(t, dir, 1, "branch", "ahead", "main")
	gitAt(t, dir, 1, "switch", "-q", "-c", "features", "origin/main")
	commits(t, dir, "f1")
	gitAt(t, dir, 1, "branch", "part")
	commits(t, dir, "f2")
	wantMerged(t, reportOf(t, dir),
		"ahead 要確認 main と同じ origin/main には無い features に無いので断られる",
		"lost 要確認 origin/main と同じ worktree gone(無い true)",
		"part 消してよい features の前 origin/main には無い",
		"tracked 要確認 origin/main と同じ origin/tracked に無いので断られる",
		"used 要確認 origin/main と同じ worktree tree(無い false)")
}

// ブランチに居ないときは、そこにだけ入っているものを、消してよいとしないこと
func TestMergedDetached(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "branch", "old", "main~1")
	gitAt(t, dir, 1, "switch", "-q", "--detach", "main")
	commits(t, dir, "d1")
	gitAt(t, dir, 1, "branch", "part")
	commits(t, dir, "d2")
	wantMerged(t, reportOf(t, dir),
		"old 消してよい origin/main の前",
		"part 要確認 HEAD の前 origin/main には無い")
}

// 消してよいものだけが消え、画面に出したあとで変わったものは残ること
func TestDeleteBranch(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "branch", "claude/old", "main~1")
	gitAt(t, dir, 1, "branch", "pushed", "main~1")
	gitAt(t, dir, 1, "push", "-q", "-u", "origin", "pushed")
	gitAt(t, dir, 1, "branch", "moved", "main~1")
	gitAt(t, dir, 1, "branch", "used", "main")
	gitAt(t, dir, 1, "branch", "taken", "main~1")
	wantSafe := func(want ...string) {
		t.Helper()
		got := []string{}
		for _, m := range reportOf(t, dir).Git.Merged {
			if m.Safe {
				got = append(got, m.Name)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("消してよいもの: %v、ほしいのは %v", got, want)
		}
	}
	wantSafe("claude/old", "moved", "pushed", "taken", "used")

	// 出したあとで、コミットが増えた・worktree で使い始めた
	base := gitAt(t, dir, 0, "rev-parse", "main~1")
	gitAt(t, dir, 1, "switch", "-q", "moved")
	commits(t, dir, "new")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "worktree", "add", "-q", filepath.Join(filepath.Dir(dir), "tree"), "taken")
	for _, name := range []string{"moved", "taken", "main", "none", "", "--all"} {
		if hash, err := DeleteBranch(dir, name); err == nil {
			t.Errorf("%q を消した(%s)", name, hash)
		}
	}
	for _, name := range []string{"claude/old", "pushed"} {
		if hash, err := DeleteBranch(dir, name); err != nil || hash != base {
			t.Errorf("%s: %q, %v", name, hash, err)
		}
	}
	if got, want := gitAt(t, dir, 0, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads"), "main\nmoved\ntaken\nused"; got != want {
		t.Errorf("残ったもの: %q、ほしいのは %q", got, want)
	}
	if !refExists(dir, "refs/remotes/origin/pushed") || gitAt(t, dir, 0, "ls-remote", "--heads", "origin", "pushed") == "" {
		t.Error("origin のブランチまで消えた")
	}
}

func TestReportWorktrees(t *testing.T) {
	base := t.TempDir()
	dir := newApp(t, base, "app", 2)
	wt := func(n string) string { return filepath.Join(dir, ".claude", "worktrees", n) }
	write(t, filepath.Join(dir, ".git", "info", "exclude"), "/.claude/\n")
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", wt("clean"))
	if s := reportOf(t, dir); s.Group != Clean || len(s.Git.Worktrees) != 1 {
		t.Errorf("きれいな worktree だけ: %s %+v", s.Group, s.Git.Worktrees)
	}
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", wt("dirty"))
	write(t, filepath.Join(wt("dirty"), "new.txt"), "n\n")
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", wt("loose"))
	commit(t, wt("loose"), 1, "l.txt", "l\n")
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", wt("gone"))
	if err := os.RemoveAll(wt("gone")); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", wt("nogit"))
	if err := os.Remove(filepath.Join(wt("nogit"), ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a.txt"), "外側の変更\n")

	s := reportOf(t, dir)
	got := map[string]Worktree{}
	for _, w := range s.Git.Worktrees {
		got[filepath.Base(w.Path)] = w
	}
	if len(got) != 5 || got["clean"].Changes != 0 || got["dirty"].Changes != 1 || got["loose"].LooseCommits != 1 ||
		!got["gone"].Missing || !got["nogit"].Missing || got["nogit"].Changes != 0 {
		t.Errorf("worktree: %+v", s.Git.Worktrees)
	}
	if s.Group != Doing {
		t.Errorf("分け方: %s", s.Group)
	}
}

func TestReportChanges(t *testing.T) {
	dir := newApp(t, t.TempDir(), "app", 1)
	commit(t, dir, 1, "名前.txt", "長い中身を持つファイル\n1\n2\n3\n")
	write(t, filepath.Join(dir, "a.txt"), "変えた\n")
	gitAt(t, dir, 1, "mv", "名前.txt", "新しい 名前.txt")
	write(t, filepath.Join(dir, "sub", "n.txt"), "n\n")
	var got []string
	for _, c := range reportOf(t, dir).Git.Changes {
		got = append(got, c.Status+" "+c.Path)
	}
	if want := " M a.txt|R  新しい 名前.txt|?? sub/"; strings.Join(got, "|") != want {
		t.Errorf("got  %q\nwant %q", strings.Join(got, "|"), want)
	}
}

// 空の一覧は null ではなく [] にする。
func TestReportJSON(t *testing.T) {
	base := t.TempDir()
	dir := newApp(t, base, "app", 1)
	write(t, filepath.Join(base, InboxFile), "# INBOX\n\n- `思いつき`\n")
	a := &App{Name: "app", Dir: dir, State: "開発中"}
	scan(a)
	r := newReport(base, []*App{a}, testNow)
	if len(r.Apps) != 1 || len(r.Inbox) != 1 || r.Inbox[0] != "思いつき" {
		t.Fatalf("%+v", r)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"changes":[]`, `"unmerged":[]`, `"merged":[]`, `"worktrees":[]`, `"todos":[]`, `"state":"開発中"`, `"unpushed":0`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s が無い: %s", want, b)
		}
	}
}
