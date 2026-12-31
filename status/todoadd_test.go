package status

import (
	"path/filepath"
	"strings"
	"testing"
)

// 新しく作った TODO.md だけが git add され、元に戻すと前の状態に戻ること
func TestCreateTodoAdds(t *testing.T) {
	repo := func(t *testing.T) string {
		dir := t.TempDir()
		initRepo(t, dir)
		write(t, filepath.Join(dir, "a.txt"), "a\n")
		write(t, filepath.Join(dir, "b.txt"), "b\n")
		gitAt(t, dir, 0, "add", "a.txt")
		return dir
	}
	status := func(t *testing.T, dir string) string {
		return strings.ReplaceAll(gitAt(t, dir, 0, "status", "--porcelain"), "\r", "")
	}
	create := func(t *testing.T, dir string, added bool, note string) *TodoChange {
		t.Helper()
		c, err := CreateTodo(dir, TodoText{Title: "一つ目"})
		if err != nil {
			t.Fatal(err)
		}
		if c.Added != added || (c.Note != "") != (note != "") || !strings.Contains(c.Note, note) {
			t.Errorf("added %v, note %q", c.Added, c.Note)
		}
		return c
	}
	undo := func(t *testing.T, c *TodoChange) {
		t.Helper()
		if err := c.Undo(); err != nil || isFile(c.File) {
			t.Errorf("元に戻らない: %v", err)
		}
	}

	t.Run("コミットの無いリポジトリ", func(t *testing.T) {
		dir := repo(t)
		before := status(t, dir)
		c := create(t, dir, true, "")
		if got := status(t, dir); !strings.Contains(got, "A  TODO.md") || !strings.Contains(got, "?? b.txt") {
			t.Errorf("%q", got)
		}
		undo(t, c)
		if got := status(t, dir); got != before {
			t.Errorf("%q\n%q", got, before)
		}
	})
	t.Run("直しても add しない", func(t *testing.T) {
		dir := repo(t)
		commit(t, dir, 0, "a.txt", "a\n")
		c := create(t, dir, true, "")
		if _, err := SetTodo(c.File, refOf(t, c.File, "一つ目"), TodoEdit{TodoText: TodoText{Title: "変えた"}}); err != nil {
			t.Fatal(err)
		}
		if got := status(t, dir); !strings.Contains(got, "AM TODO.md") {
			t.Errorf("%q", got)
		}
	})
	t.Run("コミットしたあと", func(t *testing.T) {
		dir := repo(t)
		c := create(t, dir, true, "")
		gitAt(t, dir, 0, "commit", "-q", "-m", "x")
		undo(t, c)
		if got := status(t, dir); !strings.Contains(got, "D TODO.md") {
			t.Errorf("%q", got)
		}
		// 消してあっただけのものは、もう Git に入っているので add しない
		undo(t, create(t, dir, false, ""))
	})
	t.Run("無視する設定", func(t *testing.T) {
		dir := repo(t)
		write(t, filepath.Join(dir, ".gitignore"), "TODO.md\n")
		undo(t, create(t, dir, false, "無視"))
	})
	t.Run("Git のリポジトリではない", func(t *testing.T) {
		undo(t, create(t, t.TempDir(), false, "リポジトリではない"))
	})
	t.Run("add できない", func(t *testing.T) {
		dir := repo(t)
		write(t, filepath.Join(dir, ".git", "index.lock"), "")
		undo(t, create(t, dir, false, "git add できませんでした"))
	})
}
