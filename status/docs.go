package status

// アプリの中の Markdown を探す。画面で一覧を開いたときだけ探す。

import (
	"cmp"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// docFirst は、同じフォルダの中で先に並べるもの。
var docFirst = []string{"readme", "agents", "claude", "todo"}

// FindDocs は dir の中の Markdown を、アプリのフォルダからの相対(/ 区切り)で返す。
// ルートのものを先に、残りはフォルダごとに並べる。ReadDoc で読めない所にあるもの(フォルダの外へ出るリンク)は入れない。
//
// dir が Git のとき、.gitignore で無視されたものは除く。中にある別のリポジトリは、別のアプリなので見ない。
func FindDocs(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, openError(dir, err)
	}
	defer root.Close()
	var names []string
	if isRepo(dir) {
		names, err = gitDocs(dir)
	}
	if !isRepo(dir) || err != nil { // git が使えなくても、探せる分は出す
		names = walkDocs(dir)
	}
	docs := []string{}
	for _, name := range names {
		if slices.Contains(strings.Split(name, "/"), "node_modules") {
			continue
		}
		// git は、消したあとコミットしていないものも返す
		if fi, err := root.Stat(filepath.FromSlash(name)); err == nil && fi.Mode().IsRegular() {
			docs = append(docs, name)
		}
	}
	slices.SortFunc(docs, compareDocs)
	return slices.Compact(docs), nil // 衝突しているファイルは、git が何度も返す
}

func isMarkdown(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func gitDocs(dir string) ([]string, error) {
	s, err := git(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ":(icase)*.md", ":(icase)*.markdown")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(s, func(r rune) bool { return r == 0 }), nil
}

func walkDocs(dir string) (names []string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 読めないフォルダは飛ばす
		}
		if d.IsDir() {
			if p != dir && (skipNested(d.Name()) || isRepo(p) || isLink(p)) {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, err := filepath.Rel(dir, p); err == nil && isMarkdown(rel) {
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	return names
}

func compareDocs(a, b string) int {
	rank := func(name string) int {
		base := strings.ToLower(strings.TrimSuffix(path.Base(name), path.Ext(name)))
		if i := slices.Index(docFirst, base); i >= 0 {
			return i
		}
		return len(docFirst)
	}
	folder := func(name string) string { // ルートは空
		return strings.TrimSuffix(name, path.Base(name))
	}
	return cmp.Or(
		strings.Compare(strings.ToLower(folder(a)), strings.ToLower(folder(b))),
		strings.Compare(folder(a), folder(b)),
		cmp.Compare(rank(a), rank(b)),
		strings.Compare(strings.ToLower(a), strings.ToLower(b)),
		strings.Compare(a, b),
	)
}
