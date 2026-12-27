package status

import (
	"path/filepath"
	"testing"
)

func TestUnregistered(t *testing.T) {
	base := t.TempDir()
	d := func(s string) string { return filepath.Join(base, filepath.FromSlash(s)) }
	for _, r := range []string{"Projects/game", "Projects/game/core", "Projects/game/new", "Projects/fresh", "Projects/notes", "Else/x", "Documents/skills", "Documents/other"} {
		initRepo(t, d(r))
	}
	dirs(t, base, "Projects/plain")
	apps := []*App{{Cat: "game", Dir: d("Projects/game")}, {Cat: "game", Dir: d("Projects/game/core")}, {Cat: "Projects", Dir: d("Projects/notes")}}
	apps = append(apps, &App{Cat: "Projects", Dir: d("Projects/plain")}, &App{Cat: "Skills", Dir: d("Documents/skills")}) // skills は1つだけなので、隣は見ない
	markNested(apps)
	got := Unregistered(apps)
	if len(got) != 2 || got[0] != (Found{d("Projects/fresh"), "fresh", "Projects"}) || got[1] != (Found{d("Projects/game/new"), "new", "game"}) {
		t.Errorf("%+v", got)
	}
}

func TestInspectFolder(t *testing.T) {
	base := t.TempDir()
	d := func(s string) string { return filepath.Join(base, filepath.FromSlash(s)) }
	for _, r := range []string{"yard/a", "yard/b", "yard/reg", "repo", "repo/_cmd/inner"} {
		initRepo(t, d(r))
	}
	dirs(t, base, "yard/docs", "plain/docs")
	p := t.TempDir()
	if _, err := AddProjects(p, []Project{{Cat: "G", Name: "r", Dir: d("yard/reg")}}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"yard":  "G: yard a* b* docs reg(G/r)", // 並んだリポジトリのうち、まだのものを選んでおく
		"repo":  ": repo* inner",
		"plain": ": plain* docs",
	} {
		f, err := InspectFolder(p, d(name))
		if err != nil {
			t.Fatal(err)
		}
		got := f.Cat + ":"
		for _, x := range f.Items {
			got += " " + x.Name
			if x.Pick {
				got += "*"
			}
			if x.Registered != "" {
				got += "(" + x.Registered + ")"
			}
		}
		if got != want {
			t.Errorf("%s: %q、ほしいのは %q", name, got, want)
		}
	}
	if _, err := InspectFolder(p, d("none")); err == nil {
		t.Error("無いフォルダを調べられた")
	}
}
