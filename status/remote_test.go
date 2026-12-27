package status

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRemotes(t *testing.T) {
	// 動かす人の設定(url.….insteadOf)で URL が変わらないように
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	dir := filepath.Join(t.TempDir(), "a")
	initRepo(t, dir)
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if g := gitRemote(dir); len(g.Remotes) != 0 || g.Remote != "" || g.GitHub != "" {
		t.Fatalf("リモートが無いとき: %+v", g)
	}
	run("remote", "add", "backup", `D:/my backup/a.git`)
	if g := gitRemote(dir); len(g.Remotes) != 1 || g.Remote != "" {
		t.Fatalf("origin が無いとき: %+v", g)
	}
	run("remote", "add", "origin", "https://me:secret@github.com/me/a.git")
	run("remote", "add", "upstream", "https://github.com/you/a.git")
	run("remote", "set-url", "--push", "upstream", "git@github.com:me/a.git")
	run("remote", "set-url", "--push", "--add", "upstream", "https://token@example.com/a.git")
	g := gitRemote(dir)
	want := []Remote{
		{Name: "origin", URL: "https://github.com/me/a.git", Push: []string{}},
		{Name: "backup", URL: "D:/my backup/a.git", Push: []string{}},
		{Name: "upstream", URL: "https://github.com/you/a.git", Push: []string{"git@github.com:me/a.git", "https://example.com/a.git"}},
	}
	if !reflect.DeepEqual(g.Remotes, want) || g.Remote != want[0].URL || g.GitHub != "me/a" {
		t.Fatalf("%+v", g)
	}
}

func TestHideSecret(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/me/a.git":            "https://github.com/me/a.git",
		"https://token@github.com/me/a.git":      "https://github.com/me/a.git",
		"https://me:p@ss@github.com/me/a.git":    "https://github.com/me/a.git",
		"https://github.com/me/a@b.git":          "https://github.com/me/a@b.git",
		"ssh://git@example.com:22/a.git":         "ssh://git@example.com:22/a.git",
		"ssh://me:pass@example.com/a.git":        "ssh://me@example.com/a.git",
		"git@github.com:me/a.git":                "git@github.com:me/a.git",
		"fatal: 'https://x:y@h/a' not found, 2件": "fatal: 'https://h/a' not found, 2件",
	} {
		if got := hideSecret(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}
