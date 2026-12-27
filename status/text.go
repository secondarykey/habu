package status

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// dirKey はフォルダを見分ける鍵。書き方の違いだけなら同じになる。
func dirKey(dir string) string {
	dir = filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		dir = strings.ToLower(dir)
	}
	return dir
}

var mdNoise = strings.NewReplacer(`\|`, "|", "**", "", "__", "", "`", "", "|", "/")

func readmeSummary(path, name string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	// 先頭の BOM を外す。残すと1行目の見出しが # で始まらず、本文に見える
	for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "[!") || strings.HasPrefix(l, "<") ||
			strings.HasPrefix(l, "![") || strings.HasPrefix(l, "[![") || strings.HasPrefix(l, ">") || strings.HasPrefix(l, "```") ||
			strings.EqualFold(l, name) {
			continue
		}
		return Clip(CleanText(l), 50)
	}
	return ""
}

func CleanText(s string) string {
	s = mdLinkRe.ReplaceAllString(s, "$1")
	return strings.TrimSpace(mdNoise.Replace(s))
}

func Clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
