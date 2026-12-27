package status

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// TODO.md と INBOX.md を読む。書き換えるのは todoedit.go。

var (
	// 表の行。課題の欄の \| は区切りではない
	rowRe      = regexp.MustCompile(`^\|\s*(⬜|🔧|✅|❌|⏸️?|🟡|🔴)\s*\|\s*((?:[^|\\]|\\.)*?)\s*\|`)
	checkRe    = regexp.MustCompile(`^\s*[-*]\s+\[( |x|X)\]\s+(.*)$`)
	numHeadRe  = regexp.MustCompile(`^##\s+\d+[.)．]\s*(.*)$`)
	bulletRe   = regexp.MustCompile(`^[-*]\s+(.*)$`)
	mdLinkRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	openMarks  = map[string]bool{"⬜": true, "🔧": true, "🟡": true, "🔴": true}
	statusLine = regexp.MustCompile(`^状態[:：]`)
	// 見出しの課題のうち、終わった・やらないと決めたもの
	closedHeadRe = regexp.MustCompile(`対象外|完了|済み|やらない|見送`)

	headRe      = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*$`)
	emptyHeadRe = regexp.MustCompile(`^\|\s*\|`)                                                        // 1つ目の見出しが空の表(印の列)
	ruleRe      = regexp.MustCompile(`^\|[\s:|-]*-[\s:|-]*$`)                                           // 表の見出しの下の線
	blockRe     = regexp.MustCompile("^\\s*([-*+]\\s|\\d+[.)]\\s|#|>|\\||<|```|~~~|---|\\*\\*\\*|___)") // 前の行の続きにならない行

	// 「済んだら行を消す」などと書いてあるか
	dropRe    = regexp.MustCompile(`(?:済んだ|終わった|完了した|片付いた|直した)(?:ら|もの|課題|行)[^。]*?(?:消す|消して|削除する|削除して|載せない|残さない)`)
	dropEnRe  = regexp.MustCompile(`(?i)\b(?:done|finished|completed?)\b[^.]*\b(?:remove|delete)d?\b|\b(?:remove|delete)\b[^.]*\b(?:done|finished|completed?)\b`)
	keepEnRe  = regexp.MustCompile(`(?i)\b(?:not|never)\b|n't\b`)
	todoFence = "```"

	// 表の列の見出し
	titleHeadRe  = regexp.MustCompile(`(?i)^(課題|to-?dos?|title)$`)
	detailHeadRe = regexp.MustCompile(`(?i)^(詳細|details?)$`)
	docsHeadRe   = regexp.MustCompile(`(?i)^(資料|docs?)$`)
)

// todoDoc は TODO.md を読んだもの。
type todoDoc struct {
	lines  []string // 改行も含めた行。つなげると元に戻る
	kind   string   // TodoFile.Kind
	items  []TodoItem
	marked []todoEntry // 表の行とチェックボックスの全部(終わったものも)。書いてある順
	places []todoPlace // 課題を足せる所
	drop   bool        // 済んだら行を消す決まりがある
}

// todoEntry は印のある課題1つ。
type todoEntry struct {
	at, end int  // 行の範囲(end は含まない)。チェックボックスは、続きの行も入れる
	row     bool // 表の行
	open    bool
	nested  bool     // チェックボックスの中に、別のチェックボックスがある
	cols    todoCols // 表の行なら、列の場所
	text    TodoText // 書いてあるままの文
	key     string   // 中身を見分ける鍵
}

// todoPlace は課題を足せる所。
type todoPlace struct {
	TodoPlace
	at     int      // この行の前に足す
	cells  int      // 表の列の数。チェックボックスなら 0
	cols   todoCols // 表の列の場所
	bullet string   // チェックボックスの、印までの文字(「- 」など)
}

// todoCols は表の列の場所。詳細と資料は、無ければ -1。印は 0。
type todoCols struct{ title, detail, docs int }

func (c todoCols) fields() TodoFields { return TodoFields{c.detail > 0, c.docs > 0} }

// colsOf は表の1行目から、列の場所を見出しの名前で決める。課題の列は、その名前が無ければ、詳細と資料を除いた最初の列。
func colsOf(l string) todoCols {
	c := todoCols{-1, -1, -1}
	other := -1
	for i, r := range splitCells(l) {
		name := CleanText(l[r[0]:r[1]])
		switch {
		case i == 0:
		case c.title < 0 && titleHeadRe.MatchString(name):
			c.title = i
		case c.detail < 0 && detailHeadRe.MatchString(name):
			c.detail = i
		case c.docs < 0 && docsHeadRe.MatchString(name):
			c.docs = i
		case other < 0:
			other = i
		}
	}
	if c.title < 0 {
		c.title = max(other, 1)
	}
	if c.title == c.detail {
		c.detail = -1
	}
	if c.title == c.docs {
		c.docs = -1
	}
	return c
}

// rowTextOf は表の行の、課題・詳細・資料の欄。
func rowTextOf(l string, c todoCols) TodoText {
	cells := splitCells(l)
	at := func(i int) string {
		if i < 0 || i >= len(cells) {
			return ""
		}
		return l[cells[i][0]:cells[i][1]]
	}
	return TodoText{at(c.title), at(c.detail), at(c.docs)}
}

func parseTodo(path string, a *TodoFile) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	d := readTodo(b)
	a.Kind, a.Items, a.Drop = d.kind, d.items, d.drop
	for _, p := range d.places {
		a.Places = append(a.Places, p.TodoPlace)
	}
}

// lineText は改行を除いた行。
func lineText(l string) string { return strings.TrimSuffix(strings.TrimSuffix(l, "\n"), "\r") }

func readTodo(b []byte) *todoDoc {
	d := &todoDoc{lines: strings.SplitAfter(string(b), "\n")}
	var rows, checks, heads, bullets []TodoItem
	var tables, boxes []todoPlace
	type box struct{ section, indent int }
	var last box // 最後のチェックボックスのある見出しと、その段
	title, section := "", 0
	inFence, done := false, false
	table := -1 // 今の表の1行目
	var cols todoCols
	marks := false
	first := len(d.lines) // 最初の課題か、足せる所
	endTable := func(i int) {
		if table < 0 {
			return
		}
		head := lineText(d.lines[table])
		hasRule := i-table >= 2 && ruleRe.MatchString(lineText(d.lines[table+1]))
		if marks || i-table == 2 && hasRule && emptyHeadRe.MatchString(head) {
			tables = append(tables, todoPlace{TodoPlace: TodoPlace{Title: title, TodoFields: cols.fields()}, at: i, cells: max(2, len(splitCells(head))), cols: cols})
			first = min(first, table)
		}
		table, marks = -1, false
	}
	for i := range d.lines {
		l := lineText(d.lines[i])
		if !strings.HasPrefix(l, "|") || inFence {
			endTable(i)
		}
		if strings.HasPrefix(strings.TrimSpace(l), todoFence) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(l, "|") && table < 0 {
			table, cols = i, colsOf(l)
		}
		if m := rowRe.FindStringSubmatch(l); m != nil {
			e := todoEntry{at: i, end: i + 1, row: true, open: openMarks[m[1]], cols: cols, text: rowTextOf(l, cols)}
			e.key = d.key(e)
			d.marked = append(d.marked, e)
			marks = true
			if e.open {
				rows = append(rows, TodoItem{m[1], e.text.Title, e.text.Detail, e.text.Docs, i + 1, e.key, true})
			}
			done = done || m[1] == "✅"
			continue
		}
		if m := checkRe.FindStringSubmatch(l); m != nil {
			e := todoEntry{at: i, open: m[1] == " "}
			e.end, e.nested = d.blockEnd(i, false)
			e.text, _ = d.boxText(e, m[2])
			e.key = d.key(e)
			d.marked = append(d.marked, e)
			if e.open {
				checks = append(checks, TodoItem{"⬜", e.text.Title, e.text.Detail, "", i + 1, e.key, false})
			}
			first = min(first, i)
			// 足すのは、同じ見出しの、一番外側の最後のもののあと
			end, _ := d.blockEnd(i, true)
			switch in := indentOf(l); {
			case len(boxes) == 0 || last.section != section:
				boxes = append(boxes, todoPlace{TodoPlace: TodoPlace{title, true, TodoFields{HasDetail: true}}, at: end, bullet: l[:strings.Index(l, "[")]})
				last = box{section, in}
			case in <= last.indent:
				boxes[len(boxes)-1].at = end
			}
			continue
		}
		if m := headRe.FindStringSubmatch(l); m != nil {
			title = CleanText(m[1])
			section++
		}
		if m := numHeadRe.FindStringSubmatch(l); m != nil {
			if !closedHeadRe.MatchString(m[1]) {
				heads = append(heads, TodoItem{Text: m[1]})
			}
			continue
		}
		if m := bulletRe.FindStringSubmatch(l); m != nil && !statusLine.MatchString(l) {
			bullets = append(bullets, TodoItem{Text: m[1]})
		}
	}
	endTable(len(d.lines))
	switch {
	case len(rows) > 0 || done:
		d.kind, d.items, d.places = "table", rows, tables
	case len(boxes) > 0: // 全部にチェックが付いていても、見出しを課題とは読まない
		d.kind, d.items, d.places = "checkbox", checks, boxes
	case len(heads) > 0:
		d.kind, d.items = "heading", heads
	case len(tables) > 0: // 行が1つも残っていない表
		d.kind, d.places = "table", tables
	case len(d.lines) <= 40 && len(bullets) > 0:
		d.kind, d.items = "bullet", bullets
	default:
		d.kind = "free"
	}
	for _, l := range d.lines[:first] {
		d.drop = d.drop || dropRe.MatchString(l) || dropEnRe.MatchString(l) && !keepEnRe.MatchString(l)
	}
	return d
}

// key は e の行の中身の鍵。ほかの行が増えて場所がずれても変わらない。
func (d *todoDoc) key(e todoEntry) string {
	sum := sha256.Sum256([]byte(strings.TrimSuffix(strings.ReplaceAll(strings.Join(d.lines[e.at:e.end], ""), "\r\n", "\n"), "\n")))
	return hex.EncodeToString(sum[:8])
}

// blockEnd は i 行目のチェックボックスの続きの終わり。中に別のチェックボックスがあれば、その前まで(inner ならそれも含める)。
func (d *todoDoc) blockEnd(i int, inner bool) (end int, nested bool) {
	indent := indentOf(d.lines[i])
	inFence := false
	end = i + 1
	for j := i + 1; j < len(d.lines); j++ {
		l := lineText(d.lines[j])
		fence := strings.HasPrefix(strings.TrimSpace(l), todoFence)
		if inFence {
			inFence = !fence
			end = j + 1
			continue
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		in, next := indentOf(l), j == end
		switch {
		case in >= indent+2 || next && in > indent:
			if checkRe.MatchString(l) {
				nested = true
				if !inner {
					return end, true
				}
			}
			inFence = fence
		case next && !blockRe.MatchString(l): // 字下げしていない続き
		default:
			return end, nested
		}
		end = j + 1
	}
	return end, nested
}

func indentOf(l string) (n int) {
	for _, c := range l {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4 - n%4
		default:
			return n
		}
	}
	return n
}

// splitCells は表の行の、欄ごとの範囲(前後の空白を除く)。\| は区切りではない。
func splitCells(l string) (out [][2]int) {
	i := strings.Index(l, "|") + 1
	from := i
	add := func(to int) {
		cell := l[from:to]
		left := len(cell) - len(strings.TrimLeft(cell, " \t"))
		out = append(out, [2]int{from + left, from + max(left, len(strings.TrimRight(cell, " \t")))})
	}
	for ; i < len(l); i++ {
		switch l[i] {
		case '\\':
			i++
		case '|':
			add(i)
			from = i + 1
		}
	}
	if strings.TrimSpace(l[min(from, len(l)):]) != "" { // 最後の | が無い
		add(len(l))
	}
	return out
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
