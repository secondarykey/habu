package status

import (
	"os"
	"path/filepath"
	"testing"
)

// 手元の main の遅れが出て、進めても、今のブランチ・作業中のファイル・取得した時刻は変わらないこと
func TestUpdateMain(t *testing.T) {
	dir := newRepo(t)
	if m := reportOf(t, dir).Git.Main; m != nil {
		t.Errorf("遅れていない: %+v", m)
	}
	old := gitAt(t, dir, 0, "rev-parse", "main")
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1", "f2")
	gitAt(t, dir, 1, "push", "-q", "origin", "features:main")
	gitAt(t, dir, 1, "config", "fetch.prune", "true")
	gitAt(t, dir, 1, "fetch", "-q", "origin")
	commits(t, dir, "f3")
	write(t, filepath.Join(dir, "a.txt"), "作業中\n")

	g := reportOf(t, dir).Git
	if g.Main == nil || *g.Main != (MainBranch{Name: "main", Upstream: "origin/main", Behind: 2, Movable: true}) {
		t.Fatalf("遅れている: %+v", g.Main)
	}
	head, refs := gitAt(t, dir, 0, "rev-parse", "HEAD"), gitAt(t, dir, 0, "for-each-ref", "refs/remotes", "refs/tags")
	fetched, err := os.ReadFile(filepath.Join(dir, ".git", "FETCH_HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	m, from, err := UpdateMain(dir)
	if err != nil || m == nil || from != old {
		t.Fatalf("%+v, %q, %v", m, from, err)
	}
	if got, want := gitAt(t, dir, 0, "rev-parse", "main"), gitAt(t, dir, 0, "rev-parse", "origin/main"); got != want {
		t.Errorf("main は %s、ほしいのは %s", got, want)
	}
	after := reportOf(t, dir).Git
	if after.Main != nil || after.Branch != "features" || len(after.Changes) != 1 || !after.FetchedAt.Equal(*g.FetchedAt) {
		t.Errorf("進めたあと: %+v", after)
	}
	if gitAt(t, dir, 0, "rev-parse", "HEAD") != head || gitAt(t, dir, 0, "for-each-ref", "refs/remotes", "refs/tags") != refs {
		t.Error("main のほかも変わった")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".git", "FETCH_HEAD")); string(b) != string(fetched) {
		t.Errorf("FETCH_HEAD が変わった: %q", b)
	}
	if m, _, err := UpdateMain(dir); m != nil || err != nil {
		t.Errorf("もう追い付いている: %+v, %v", m, err)
	}
}

// 使っている main や、main にしか無いコミットがあるときは、遅れだけを出して進めないこと
func TestUpdateMainKept(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1")
	gitAt(t, dir, 1, "push", "-q", "origin", "features:main")
	want := func(x MainBranch) {
		t.Helper()
		x.Name, x.Upstream, x.Behind = "main", "origin/main", 1
		if m := reportOf(t, dir).Git.Main; m == nil || *m != x {
			t.Errorf("%+v、ほしいのは %+v", m, x)
		}
		old := gitAt(t, dir, 0, "rev-parse", "main")
		if m, _, err := UpdateMain(dir); err == nil {
			t.Errorf("進めた: %+v", m)
		}
		if gitAt(t, dir, 0, "rev-parse", "main") != old {
			t.Error("main が動いた")
		}
	}
	gitAt(t, dir, 1, "switch", "-q", "main")
	want(MainBranch{Current: true})

	gitAt(t, dir, 1, "switch", "-q", "features")
	tree := filepath.Join(filepath.Dir(dir), "tree")
	gitAt(t, dir, 1, "worktree", "add", "-q", tree, "main")
	want(MainBranch{Worktree: "tree"})

	commits(t, tree, "m4")
	gitAt(t, dir, 1, "worktree", "remove", tree)
	want(MainBranch{Ahead: 1})

	gitAt(t, dir, 1, "branch", "-q", "-D", "main")
	if m := reportOf(t, dir).Git.Main; m != nil {
		t.Errorf("手元に main が無い: %+v", m)
	}
}
