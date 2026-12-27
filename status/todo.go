package status

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// TODO.md と INBOX.md を読む。

var (
	rowRe      = regexp.MustCompile(`^\|\s*(⬜|🔧|✅|❌|⏸️?|🟡|🔴)\s*\|\s*(.*?)\s*\|`)
	checkRe    = regexp.MustCompile(`^\s*[-*]\s+\[( |x|X)\]\s+(.*)$`)
	numHeadRe  = regexp.MustCompile(`^##\s+\d+[.)．]\s*(.*)$`)
	bulletRe   = regexp.MustCompile(`^[-*]\s+(.*)$`)
	mdLinkRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	openMarks  = map[string]bool{"⬜": true, "🔧": true, "🟡": true, "🔴": true}
	statusLine = regexp.MustCompile(`^状態[:：]`)
	// 見出しの課題のうち、終わった・やらないと決めたもの
	closedHeadRe = regexp.MustCompile(`対象外|完了|済み|やらない|見送`)
)

func parseTodo(path string, a *TodoFile) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")

	var rows, checks, heads, bullets []TodoItem
	inFence := false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := rowRe.FindStringSubmatch(l); m != nil {
			if openMarks[m[1]] {
				rows = append(rows, TodoItem{m[1], m[2]})
			}
			continue
		}
		if m := checkRe.FindStringSubmatch(l); m != nil {
			if m[1] == " " {
				checks = append(checks, TodoItem{"⬜", m[2]})
			}
			continue
		}
		if m := numHeadRe.FindStringSubmatch(l); m != nil {
			if !closedHeadRe.MatchString(m[1]) {
				heads = append(heads, TodoItem{"", m[1]})
			}
			continue
		}
		if m := bulletRe.FindStringSubmatch(l); m != nil && !statusLine.MatchString(l) {
			bullets = append(bullets, TodoItem{"", m[1]})
		}
	}
	switch {
	case len(rows) > 0 || hasStatusTable(lines):
		a.Kind, a.Items = "table", rows
	case len(checks) > 0:
		a.Kind, a.Items = "checkbox", checks
	case len(heads) > 0:
		a.Kind, a.Items = "heading", heads
	case len(lines) <= 40 && len(bullets) > 0:
		a.Kind, a.Items = "bullet", bullets
	default:
		a.Kind = "free"
	}
}

func hasStatusTable(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "| ✅") {
			return true
		}
	}
	return false
}

// Inbox は INBOX.md の `- ` の行(チェック済みの `- [x]` は除く)を返す。
func Inbox(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	inFence := false
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := checkRe.FindStringSubmatch(l); m != nil {
			if m[1] == " " {
				out = append(out, m[2])
			}
			continue
		}
		if m := bulletRe.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// AddInbox は、データのフォルダ data の INBOX.md の最後に text を1行足す。ファイルが無ければ作る。
func AddInbox(data, text string) error {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return errors.New(lang.T("メモを書いてください", "Enter a note"))
	}
	file := filepath.Join(data, InboxFile)
	b, err := os.ReadFile(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(data, 0o755); err != nil {
			return err
		}
		b = []byte("# INBOX\n\n")
	case err != nil:
		return err
	}
	nl := "\n"
	if bytes.Contains(b, []byte("\r\n")) {
		nl = "\r\n"
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, nl...)
	}
	return replaceFile(file, append(b, "- "+text+nl...))
}
