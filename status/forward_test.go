package status

import (
	"path/filepath"
	"strings"
	"testing"
)

// newMerged は、features に1つコミットして、それをマージした origin/main を作る。今のブランチは features で、マージをまだ取り込んでいない。
// extra があれば、マージのあとの main に、そのファイルを足すコミットも入れる。
func newMerged(t *testing.T, extra ...string) string {
	t.Helper()
	dir := newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commit(t, dir, 1, "f.txt", "f1\n")
	gitAt(t, dir, 1, "push", "-q", "origin", "features")
	gitAt(t, dir, 1, "switch", "-q", "-c", "work", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge", "features")
	for _, f := range extra {
		commit(t, dir, 1, f, "origin\n")
	}
	gitAt(t, dir, 1, "push", "-q", "origin", "work:main")
	gitAt(t, dir, 1, "switch", "-q", "features")
	gitAt(t, dir, 1, "branch", "-q", "-D", "work")
	return dir
}

// refused は、進めずに理由を返し、HEAD も手元のファイルの状態も変わらないことを確かめ、その理由を返す。
func refused(t *testing.T, dir, name string) string {
	t.Helper()
	state := func() string {
		return gitAt(t, dir, 0, "symbolic-ref", "HEAD") + "\n" + gitAt(t, dir, 0, "for-each-ref") + "\n" + gitAt(t, dir, 0, "status", "--porcelain", "--ignored") + "\n" + gitAt(t, dir, 0, "diff", "HEAD")
	}
	old := state()
	f, _, err := UpdateCurrent(dir, name)
	if err == nil {
		t.Fatalf("進めた: %+v", f)
	}
	if now := state(); now != old {
		t.Errorf("変わった:\n%s\n前:\n%s", now, old)
	}
	return err.Error()
}

// マージのあとの今のブランチを進めても、コミットは増えず、ぶつからない未コミットの変更と origin のブランチは変わらないこと
func TestUpdateCurrent(t *testing.T) {
	dir := newMerged(t)
	g := reportOf(t, dir).Git
	if g.Forward == nil || *g.Forward != (Forward{Name: "features", Upstream: "origin/main", Behind: 1, Merges: 1}) {
		t.Fatalf("マージだけ: %+v", g.Forward)
	}

	dir = newMerged(t, "new.txt")
	g = reportOf(t, dir).Git
	if g.Forward == nil || *g.Forward != (Forward{Name: "features", Upstream: "origin/main", Behind: 2, Merges: 1}) {
		t.Fatalf("ほかのコミットも: %+v", g.Forward)
	}
	// 設定で別の動きにされないこと
	gitAt(t, dir, 1, "config", "branch.features.mergeOptions", "--squash")
	gitAt(t, dir, 1, "config", "merge.autoStash", "true")
	old, refs := gitAt(t, dir, 0, "rev-parse", "HEAD"), gitAt(t, dir, 0, "for-each-ref", "refs/remotes", "refs/heads/main")
	write(t, filepath.Join(dir, "a.txt"), "作業中\n")
	write(t, filepath.Join(dir, "memo.txt"), "メモ\n")
	write(t, filepath.Join(dir, "staged.txt"), "ステージ\n")
	gitAt(t, dir, 0, "add", "staged.txt")
	status := gitAt(t, dir, 0, "status", "--porcelain")

	f, from, err := UpdateCurrent(dir, "features")
	if err != nil || f == nil || from != old {
		t.Fatalf("%+v, %q, %v", f, from, err)
	}
	if got, want := gitAt(t, dir, 0, "rev-parse", "refs/heads/features"), gitAt(t, dir, 0, "rev-parse", "origin/main"); got != want {
		t.Errorf("features は %s、ほしいのは %s", got, want)
	}
	if gitAt(t, dir, 0, "for-each-ref", "refs/remotes", "refs/heads/main") != refs {
		t.Error("ほかのブランチも変わった")
	}
	if read(t, filepath.Join(dir, "new.txt")) != "origin\n" {
		t.Error("ファイルが新しくなっていない")
	}
	if got := gitAt(t, dir, 0, "status", "--porcelain"); got != status || read(t, filepath.Join(dir, "a.txt")) != "作業中\n" {
		t.Errorf("未コミットの変更が変わった:\n%s\n前:\n%s", got, status)
	}
	if after := reportOf(t, dir).Git; after.Forward != nil || after.Branch != "features" {
		t.Errorf("進めたあと: %+v", after)
	}
	if f, _, err := UpdateCurrent(dir, "features"); f != nil || err != nil {
		t.Errorf("もう追い付いている: %+v, %v", f, err)
	}
}

// 自分だけのコミットがあるとき(squash でマージしたあとも)と、今のブランチが変わっていたときは、進めないこと
func TestUpdateCurrentKept(t *testing.T) {
	none := func(what, dir string) {
		t.Helper()
		if f := reportOf(t, dir).Git.Forward; f != nil {
			t.Errorf("%s: %+v", what, f)
		}
	}
	dir := newMerged(t)
	if why := refused(t, dir, "main"); !strings.Contains(why, "main") {
		t.Errorf("今のブランチが変わっていた: %s", why)
	}
	commits(t, dir, "f2")
	none("自分だけのコミットがある", dir)
	refused(t, dir, "features")

	gitAt(t, dir, 1, "switch", "-q", "--detach", "HEAD~1")
	none("ブランチに居ない", dir)
	if _, _, err := UpdateCurrent(dir, ""); err == nil {
		t.Error("ブランチに居ないのに進めた")
	}

	dir = newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "work")
	commit(t, dir, 1, "f.txt", "f1\n")
	gitAt(t, dir, 1, "push", "-q", "origin", "work:main")
	gitAt(t, dir, 1, "switch", "-q", "-c", "features", "main")
	commit(t, dir, 2, "f.txt", "f1\n")
	none("squash でマージした", dir)
	refused(t, dir, "features")
}

// 進めると失われる変更があれば、何も変えずに、どのファイルかを返すこと
func TestUpdateCurrentBlocked(t *testing.T) {
	check := func(what, dir, file string) {
		t.Helper()
		if why := refused(t, dir, "features"); !strings.Contains(why, file) || strings.Contains(why, "git merge") {
			t.Errorf("%s: %s", what, why)
		}
	}
	dir := newMerged(t, "新しい 名前.txt", "b.log")
	write(t, filepath.Join(dir, "新しい 名前.txt"), "手元\n")
	check("Git に入れていない", dir, "新しい 名前.txt")
	gitAt(t, dir, 0, "add", "新しい 名前.txt")
	check("ステージした", dir, "新しい 名前.txt")
	gitAt(t, dir, 0, "rm", "-q", "-f", "新しい 名前.txt")

	write(t, filepath.Join(dir, ".git", "info", "exclude"), "*.log\n")
	write(t, filepath.Join(dir, "b.log"), "手元\n")
	check("無視している", dir, "b.log")
	if read(t, filepath.Join(dir, "b.log")) != "手元\n" {
		t.Error("無視しているファイルを上書きした")
	}

	dir = newMerged(t, "a.txt")
	write(t, filepath.Join(dir, "a.txt"), "手元\n")
	check("変更した", dir, "a.txt")
}

// 今のブランチが main でも、同じように進められること
func TestUpdateCurrentMain(t *testing.T) {
	dir := newMerged(t)
	gitAt(t, dir, 1, "switch", "-q", "main")
	g := reportOf(t, dir).Git
	if g.Forward == nil || *g.Forward != (Forward{Name: "main", Upstream: "origin/main", Behind: 2, Merges: 1}) || g.Main == nil || !g.Main.Current {
		t.Fatalf("%+v %+v", g.Forward, g.Main)
	}
	if f, _, err := UpdateCurrent(dir, "main"); err != nil || f == nil {
		t.Fatalf("%+v, %v", f, err)
	}
	if g := reportOf(t, dir).Git; g.Forward != nil || g.Main != nil || read(t, filepath.Join(dir, "f.txt")) != "f1\n" {
		t.Errorf("進めたあと: %+v %+v", g.Forward, g.Main)
	}
}
