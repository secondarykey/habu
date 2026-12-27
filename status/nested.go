package status

// アプリの中にある別のリポジトリ(game の中の core、toolbox の中の _cmd/viewer など)を探す。
// 別の1アプリとして登録するものなので、親の側では数えない(課題・技術・仕組みが二重に出ないように)。

import (
	"os"
	"path/filepath"
	"strings"
)

const nestedDepth = 3 // アプリの何段下のフォルダまで探すか

// findNested は dir の中にある別のリポジトリのフォルダを返す。見つけたリポジトリの中までは降りない。
//
// dir が Git のとき、.gitignore で無視されたフォルダの「中」も見ない(テストが作るリポジトリなどを拾わないため)。
// 無視されたフォルダそのものがリポジトリなら拾う(親の .gitignore に /core/ のように書いて置く形)。
func findNested(dir string) []string {
	var out []string
	level := []string{dir}
	for depth := 1; depth <= nestedDepth && len(level) > 0; depth++ {
		var next []string
		for _, parent := range level {
			entries, err := os.ReadDir(parent)
			if err != nil {
				continue
			}
			for _, e := range entries {
				sub := filepath.Join(parent, e.Name())
				if !e.IsDir() || skipNested(e.Name()) || isLink(sub) {
					continue
				}
				switch {
				case isWorktree(sub): // 同じリポジトリの別の作業ツリー。別のアプリではない
				case isRepo(sub):
					out = append(out, sub)
				default:
					next = append(next, sub)
				}
			}
		}
		if depth < nestedDepth && isRepo(dir) {
			next = dropIgnored(dir, next)
		}
		level = next
	}
	return out
}

func skipNested(name string) bool {
	return strings.HasPrefix(name, ".") || skipDirs[name] || setupSkip[name]
}

// isWorktree は git worktree で作った作業ツリーか(.git がファイルで、元のリポジトリの worktrees を指す)。
func isWorktree(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, ".git"))
	return err == nil && strings.Contains(filepath.ToSlash(string(b)), "/worktrees/")
}

// dropIgnored は dirs から、repo の .gitignore で無視されているものを除く。
func dropIgnored(repo string, dirs []string) []string {
	if len(dirs) == 0 {
		return dirs
	}
	var in strings.Builder
	for _, d := range dirs {
		rel, err := filepath.Rel(repo, d)
		if err != nil {
			continue
		}
		in.WriteString(filepath.ToSlash(rel) + "\x00")
	}
	cmd := gitCommand("--no-optional-locks", "-C", repo, "check-ignore", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(in.String())
	b, _ := cmd.Output() // 無視されたものが1つも無いと終了コードが 1 になるので、エラーは見ない
	ignored := map[string]bool{}
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			ignored[dirKey(filepath.Join(repo, filepath.FromSlash(p)))] = true
		}
	}
	var out []string
	for _, d := range dirs {
		if !ignored[dirKey(d)] {
			out = append(out, d)
		}
	}
	return out
}

// markNested は、apps のそれぞれの中にある別のアプリとリポジトリを調べる。登録していないリポジトリも、親の側では数えない。
func markNested(apps []*App) {
	dirs := make([]string, len(apps))
	for i, a := range apps {
		dirs[i] = a.Dir
	}
	each(apps, func(a *App) { a.markNested(dirs) })
}

// markNested は a の分だけを調べる。dirs は登録した全アプリのフォルダ。
func (a *App) markNested(dirs []string) {
	a.Nested = map[string]bool{}
	for _, dir := range dirs {
		if rel, err := filepath.Rel(a.Dir, dir); err == nil && rel != "." && filepath.IsLocal(rel) {
			a.Nested[dirKey(dir)] = true
		}
	}
	a.repos = findNested(a.Dir)
	for _, dir := range a.repos {
		a.Nested[dirKey(dir)] = true
	}
}
