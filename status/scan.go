package status

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 1つのアプリのフォルダを調べる(Git の状態・TODO.md・README.md の名前・AGENTS.md の大きさ)。

func scan(a *App) {
	if !a.Missing {
		a.GitInfo = gitState(a.Dir)
	}
	a.scanFiles()
}

// scanFiles は Git の状態のほかを調べる。GitInfo を先に入れておくこと。
func (a *App) scanFiles() {
	a.scanAgents()
	if a.Missing {
		return
	}
	if a.Last == "" {
		a.Last = lastModified(a.Dir, a.isNested)
	}
	a.Readme = readmeOf(a.Dir)
	a.scanTodos()
}

func (a *App) scanAgents() {
	a.Agents = -1
	if fi, err := os.Stat(filepath.Join(a.Dir, "AGENTS.md")); err == nil && !fi.IsDir() {
		a.Agents = int(fi.Size())
	}
}

// todoNames は課題のファイルの名前。先にあるものを使う
var todoNames = []string{"TODO.md", "todo.md", "Todo.md"}

func (a *App) scanTodos() {
	dir := a.Dir
	addTodo := func(sub string) {
		for _, f := range todoNames {
			p := filepath.Join(dir, filepath.FromSlash(sub), f)
			if _, err := os.Stat(p); err == nil {
				t := &TodoFile{Label: a.Name, File: p}
				if sub != "" {
					t.Label = a.Name + "/" + sub
				}
				parseTodo(p, t)
				a.Todos = append(a.Todos, t)
				return
			}
		}
	}
	addTodo("")
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			// commands は Claude Code のコマンドの元。/todo の定義 todo.md は課題ではない(Windows は大文字小文字を区別しない)
			if e.IsDir() && !skipDirs[e.Name()] && e.Name() != "commands" && !strings.HasPrefix(e.Name(), ".") && !a.isNested(filepath.Join(dir, e.Name())) {
				addTodo(e.Name())
			}
		}
	}
}

func (a *App) scanSetup() {
	if a.Missing {
		a.Setup = &SetupInfo{}
		return
	}
	a.Tech = detectTech(a.Dir, a.isNested)
	a.Setup = detectSetup(a.Dir, a.Git, a.isNested)
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "bin": true, ".claude": true}

// 深さ3までのファイルで一番新しい更新日(Git 管理外のとき)。nested のフォルダは見ない
func lastModified(dir string, nested func(string) bool) string {
	var newest time.Time
	base := strings.Count(dir, string(filepath.Separator))
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (skipDirs[d.Name()] || nested(p) || strings.Count(p, string(filepath.Separator))-base > 3) {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	if newest.IsZero() {
		return ""
	}
	return newest.Format("2006-01-02")
}

// シンボリックリンク・ジャンクションは実体が別の場所で管理されているので見ない。
// Windows のジャンクションは Lstat ではただのフォルダに見えることがあるので Readlink でも確かめる。
func isLink(dir string) bool {
	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	_, err := os.Readlink(dir)
	return err == nil
}
