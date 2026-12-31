package status

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFindDocs(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "app")
	write(t, filepath.Join(base, "secret.md"), "外")
	for _, name := range []string{
		"zeta.md", "TODO.md", "CLAUDE.md", "AGENTS.md", "Readme.MD", "Change log.markdown", "main.go",
		"docs/使い方.md", "docs/README.md", "docs/api/a.md", "Bench/b.md",
		"node_modules/x/README.md", "web/node_modules/y/README.md",
	} {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), "x")
	}
	if err := os.MkdirAll(filepath.Join(dir, "folder.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.Symlink(filepath.Join(base, "secret.md"), filepath.Join(dir, "link.md")) // Windows では作れないことがある
	initRepo(t, filepath.Join(dir, "core"))
	write(t, filepath.Join(dir, "core", "README.md"), "別のリポジトリ")

	want := []string{
		"Readme.MD", "AGENTS.md", "CLAUDE.md", "TODO.md", "Change log.markdown", "zeta.md",
		"Bench/b.md", "docs/README.md", "docs/使い方.md", "docs/api/a.md",
	}
	check := func(when string, want []string) {
		t.Helper()
		if got, err := FindDocs(dir); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q, %v\nほしいもの: %q", when, got, err, want)
		}
	}
	check("Git 管理外", want)

	initRepo(t, dir)
	check("コミット前", want)

	write(t, filepath.Join(dir, ".gitignore"), "/zeta.md\n/out/\n")
	write(t, filepath.Join(dir, "out", "a.md"), "x")
	write(t, filepath.Join(dir, ".github", "pr.md"), "x")
	gitAt(t, dir, 1, "add", "docs", "Bench")
	if err := os.Remove(filepath.Join(dir, "Bench", "b.md")); err != nil { // 消しただけで、まだコミットしていない
		t.Fatal(err)
	}
	check("Git", []string{
		"Readme.MD", "AGENTS.md", "CLAUDE.md", "TODO.md", "Change log.markdown",
		".github/pr.md", "docs/README.md", "docs/使い方.md", "docs/api/a.md",
	})

	if got, err := FindDocs(t.TempDir()); err != nil || got == nil || len(got) != 0 {
		t.Errorf("1つも無い: %#v, %v", got, err)
	}
	if _, err := FindDocs(filepath.Join(base, "none")); err == nil {
		t.Error("無いフォルダを探せた")
	}
}
