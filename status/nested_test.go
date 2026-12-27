package status

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
}

func names(apps []*App) string {
	var xs []string
	for _, a := range apps {
		xs = append(xs, a.Name)
	}
	return strings.Join(xs, " ")
}

const todoTable = "| | 課題 |\n|---|---|\n| ⬜ | やる |\n"

// 中のリポジトリを見つけて、親の側では数えないこと
func TestMarkNested(t *testing.T) {
	base := t.TempDir()
	in := func(p string) string { return filepath.Join(base, filepath.FromSlash(p)) }

	// 直下(親の .gitignore に名指しで書いてある)
	initRepo(t, in("game"))
	write(t, in("game/.gitignore"), "/core/\n")
	write(t, in("game/TODO.md"), todoTable)
	write(t, in("game/log/TODO.md"), todoTable) // ただのサブフォルダは親の課題のまま
	initRepo(t, in("game/core"))
	write(t, in("game/core/TODO.md"), todoTable)
	write(t, in("game/core/go.mod"), "module core\n")
	write(t, in("game/core/version"), "1.2.3\n")
	// 1段深い所
	initRepo(t, in("toolbox"))
	write(t, in("toolbox/.gitignore"), "_cmd/viewer/\n")
	write(t, in("toolbox/_cmd/a.go"), "package a\n")
	initRepo(t, in("toolbox/_cmd/viewer"))
	// 無視されたフォルダの中にテストが作ったリポジトリ
	initRepo(t, in("builder"))
	write(t, in("builder/.gitignore"), "testing_work\n")
	initRepo(t, in("builder/testing_work/load"))
	// 作業ツリー
	write(t, in("builder/wt/.git"), "gitdir: "+filepath.ToSlash(in("builder"))+"/.git/worktrees/wt\n")
	// Git でない置き場
	initRepo(t, in("mono/log"))

	apps := []*App{
		{Cat: "game", Name: "game/game", Dir: in("game")},
		{Cat: "game", Name: "game/core", Dir: in("game/core")},
		{Cat: "Tools", Name: "Tools/toolbox", Dir: in("toolbox")},
		{Cat: "Projects", Name: "Projects/builder", Dir: in("builder")},
		{Cat: "Projects", Name: "Projects/mono", Dir: in("mono")},
	}
	markNested(apps)
	for i, want := range []string{"game/core", "", "toolbox/_cmd/viewer", "", "mono/log"} {
		var got []string
		for _, dir := range apps[i].repos {
			rel, _ := filepath.Rel(base, dir)
			got = append(got, filepath.ToSlash(rel))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s の中のリポジトリ: %v、ほしいのは %q", apps[i].Name, got, want)
		}
	}
	for _, a := range apps {
		scan(a)
		a.scanSetup()
	}
	parent, core := apps[0], apps[1]
	if len(parent.Todos) != 2 || parent.Todos[1].Label != "game/game/log" {
		t.Errorf("game の TODO: %+v", parent.Todos)
	}
	if len(parent.Tech) != 0 || len(parent.Setup.Versions) != 0 {
		t.Errorf("game に core の技術・版が混ざった: %v %v", parent.Tech, parent.Setup.Versions)
	}
	if len(core.Todos) != 1 || core.Todos[0].Label != "game/core" {
		t.Errorf("core の TODO: %+v", core.Todos)
	}
	if strings.Join(core.Tech, " ") != "Go" || len(core.Setup.Versions) != 1 {
		t.Errorf("core の技術・版: %v %v", core.Tech, core.Setup.Versions)
	}
}

// 中のフォルダが Git でなくても、登録してあれば親の側では数えないこと
func TestNestedPlain(t *testing.T) {
	base := t.TempDir()
	plain := filepath.Join(base, "p", "plain")
	write(t, filepath.Join(plain, "TODO.md"), todoTable)
	apps := []*App{{Name: "X/p", Dir: filepath.Join(base, "p")}, {Name: "X/plain", Dir: plain}}
	markNested(apps)
	scan(apps[0])
	if len(apps[0].Todos) != 0 {
		t.Errorf("親の側でも数えている: %+v", apps[0].Todos)
	}
}
