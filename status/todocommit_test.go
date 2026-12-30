package status

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TODO.md だけがコミットされ、ほかの変更はステージの有無も含めて残ること。断ったときは何も変わらないこと
func TestCommitTodo(t *testing.T) {
	repo := func(t *testing.T) (dir, file string) {
		dir = t.TempDir()
		initRepo(t, dir)
		for _, c := range [][2]string{{"user.name", "t"}, {"user.email", "t@example.com"}, {"commit.gpgsign", "false"}, {"core.autocrlf", "false"}} {
			gitAt(t, dir, 0, "config", c[0], c[1])
		}
		return dir, filepath.Join(dir, "TODO.md")
	}
	// a.txt はステージ済み、b.txt はステージしていない変更、c.txt は新しいファイル
	busy := func(t *testing.T, more ...string) (dir, file string) {
		dir, file = repo(t)
		write(t, filepath.Join(dir, "a.txt"), "a\n")
		write(t, filepath.Join(dir, "b.txt"), "b\n")
		for _, f := range more {
			write(t, filepath.Join(dir, f), todoTable)
		}
		gitAt(t, dir, 0, "add", "-A")
		gitAt(t, dir, 0, "commit", "-q", "-m", "x")
		write(t, filepath.Join(dir, "a.txt"), "a2\n")
		gitAt(t, dir, 0, "add", "a.txt")
		write(t, filepath.Join(dir, "b.txt"), "b2\n")
		write(t, filepath.Join(dir, "c.txt"), "c\n")
		return
	}
	const rest = "M  a.txt\n M b.txt\n?? c.txt"
	state := func(t *testing.T, dir string) string {
		t.Helper()
		out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimRight(string(out), "\n")
	}
	ok := func(t *testing.T, dir, file, path, left string) {
		t.Helper()
		hash, err := CommitTodo(file, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := gitAt(t, dir, 0, "log", "-1", "--format=%h %s"); got != hash+" docs: TODOの更新" {
			t.Errorf("%q", got)
		}
		if got := gitAt(t, dir, 0, "show", "--root", "--format=", "--name-only", "HEAD"); got != path {
			t.Errorf("コミットしたもの: %q", got)
		}
		if got := state(t, dir); got != left {
			t.Errorf("残り: %q", got)
		}
	}
	refuse := func(t *testing.T, dir, file, reason string) {
		t.Helper()
		before, head := state(t, dir), gitAt(t, dir, 0, "rev-parse", "--all")
		if _, err := CommitTodo(file, ""); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%v", err)
		}
		if got := state(t, dir); got != before || gitAt(t, dir, 0, "rev-parse", "--all") != head {
			t.Errorf("変わった: %q\n%q", before, got)
		}
	}
	changed := strings.Replace(todoTable, "やる", "変えた", 1)

	t.Run("変えたもの", func(t *testing.T) {
		dir, file := busy(t, "TODO.md")
		write(t, file, changed)
		ok(t, dir, file, "TODO.md", rest)
		refuse(t, dir, file, "変更はありません")
	})
	t.Run("一部だけステージしてあるもの", func(t *testing.T) {
		dir, file := busy(t, "TODO.md")
		write(t, file, changed)
		gitAt(t, dir, 0, "add", "TODO.md")
		write(t, file, changed+"| ⬜ | 次 |\n")
		ok(t, dir, file, "TODO.md", rest)
	})
	t.Run("新しいもの", func(t *testing.T) {
		dir, file := busy(t)
		write(t, file, todoTable)
		ok(t, dir, file, "TODO.md", rest)
	})
	t.Run("中のフォルダのもの", func(t *testing.T) {
		dir, file := busy(t, "TODO.md", "sub/TODO.md")
		write(t, file, changed)
		write(t, filepath.Join(dir, "sub", "TODO.md"), changed)
		ok(t, dir, filepath.Join(dir, "sub", "TODO.md"), "sub/TODO.md", " M TODO.md\n"+rest)
	})
	t.Run("大文字小文字が違う名前で Git に入っているもの", func(t *testing.T) {
		dir, _ := busy(t, "todo.md")
		file := filepath.Join(dir, "TODO.md")
		if !isFile(file) {
			t.Skip("大文字小文字を区別するファイルシステム")
		}
		write(t, file, changed)
		ok(t, dir, file, "todo.md", rest)
	})
	t.Run("コミットの無いリポジトリ", func(t *testing.T) {
		dir, file := repo(t)
		write(t, filepath.Join(dir, "a.txt"), "a\n")
		gitAt(t, dir, 0, "add", "a.txt")
		write(t, file, todoTable)
		ok(t, dir, file, "TODO.md", "A  a.txt")
	})
	t.Run("フックが断る", func(t *testing.T) {
		for _, more := range [][]string{{"TODO.md"}, nil} { // 変えたものと、新しいもの
			dir, file := busy(t, more...)
			write(t, file, changed)
			hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
			write(t, hook, "#!/bin/sh\necho だめ >&2\nexit 1\n")
			if err := os.Chmod(hook, 0o755); err != nil {
				t.Fatal(err)
			}
			refuse(t, dir, file, "だめ")
		}
	})
	t.Run("無視する設定", func(t *testing.T) {
		dir, file := busy(t)
		write(t, filepath.Join(dir, ".gitignore"), "TODO.md\n")
		write(t, file, todoTable)
		refuse(t, dir, file, "無視")
	})
	t.Run("ブランチに居ない", func(t *testing.T) {
		dir, file := busy(t, "TODO.md")
		gitAt(t, dir, 0, "checkout", "-q", "--detach")
		write(t, file, changed)
		refuse(t, dir, file, "detached HEAD")
	})
	t.Run("マージの途中", func(t *testing.T) {
		dir, file := busy(t, "TODO.md")
		write(t, filepath.Join(dir, ".git", "MERGE_HEAD"), gitAt(t, dir, 0, "rev-parse", "HEAD")+"\n")
		write(t, file, changed)
		refuse(t, dir, file, "途中")
	})
	t.Run("衝突したまま", func(t *testing.T) {
		dir, file := repo(t)
		commit(t, dir, 0, "TODO.md", todoTable)
		write(t, file, changed)
		gitAt(t, dir, 0, "stash", "-q")
		commit(t, dir, 0, "TODO.md", strings.Replace(todoTable, "やる", "ほか", 1))
		exec.Command("git", "-C", dir, "stash", "pop", "-q").Run() // 衝突して失敗する
		if got := state(t, dir); got != "UU TODO.md" {
			t.Fatalf("%q", got)
		}
		refuse(t, dir, file, "衝突")
	})
}
