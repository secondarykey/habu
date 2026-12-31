package status

// TODO.md の課題を1つだけ書き換える。扱うのは表の行とチェックボックスで、ほかの行と改行の形は変えない。

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/secondarykey/habu/lang"
)

// TodoRef は TODO.md の課題1つを指す。
type TodoRef struct {
	Line int    `json:"line"` // 調べたときの行(1から)
	Key  string `json:"key"`  // そのときの中身の鍵。違っていれば書き換えない
}

// TodoText は課題の文。書いてあるままの Markdown で、詳細と資料は、欄が無いか何も書いてなければ空。
type TodoText struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Docs   string `json:"docs"`
}

// TodoEdit は課題の文と、作業中(🔧)か。
type TodoEdit struct {
	TodoText
	Doing *bool `json:"doing"` // nil なら印は変えない。チェックボックスには作業中の印が無いので、いつも nil
}

// TodoSourceText は書き換える前の課題と、書ける欄。
type TodoSourceText struct {
	TodoEdit
	TodoFields
}

// TodoChange は書き換えた TODO.md。Undo で戻せる。
type TodoChange struct {
	File          string
	before, after []byte
	created       bool // ファイルを新しく作った

	Added bool   // 新しく作って git add した
	Note  string // 新しく作ったが git add できなかった理由
}

// errTodoChanged は、調べたあとで TODO.md が変わっていた。
func errTodoChanged() error {
	return errors.New(lang.T("TODO.md がほかで変わっていたので、書き換えませんでした", "TODO.md was changed elsewhere, so nothing was written"))
}

// TodoSource は課題を、SetTodo に渡す形で返す。
func TodoSource(file string, ref TodoRef) (*TodoSourceText, error) {
	d, _, err := openTodo(file)
	if err != nil {
		return nil, err
	}
	e, err := d.find(ref)
	if err != nil {
		return nil, err
	}
	s := &TodoSourceText{TodoEdit{TodoText: e.text}, e.fields()}
	if e.row && e.open {
		s.Doing = &e.doing
	}
	return s, nil
}

func (e *todoEntry) fields() TodoFields {
	if e.row {
		return e.cols.fields()
	}
	return TodoFields{HasDetail: true}
}

// NewTodo は、新しく作る TODO.md の、課題の前まで。書き方の決まりも入れておき、誰がどの道具で足しても同じ形になるようにする。
// habu-cli の rules.md にも同じ形を載せている。
func NewTodo() string {
	return lang.T(`# TODO

課題は下の表に1行ずつ書く。済んだら状態を ✅ にする(行は残す)。

- 課題: 「何をどうする」を30字くらいまでで書く。経緯や日付は入れない
- 詳細: 背景や条件を1〜3文で書く。長くなるなら別のファイルに書き、資料からリンクする

状態: ⬜ 未着手 / 🔧 作業中 / ✅ 済み

| | 課題 | 詳細 | 資料 |
|---|---|---|---|
`, `# TODO

Write one to-do per row in the table below. When it is done, set the status to ✅ and keep the row.

- To-do: what to do, in about 60 characters. Leave out background and dates
- Details: background and conditions in one to three sentences. If it gets longer, use a separate file and link to it in Docs

Status: ⬜ Not started / 🔧 In progress / ✅ Done

| | To-do | Details | Docs |
|---|---|---|---|
`)
}

// CreateTodo は、TODO.md の無いフォルダ dir に、課題が1つ入った TODO.md を作る。
func CreateTodo(dir string, text TodoText) (*TodoChange, error) {
	d := readTodo([]byte(NewTodo()))
	line, _, err := d.places[0].row(text)
	if err != nil {
		return nil, err
	}
	return createTodo(dir, line+"\n")
}

// CreateEmptyTodo は、TODO.md の無いフォルダ dir に、課題のまだ無い TODO.md を作る。
func CreateEmptyTodo(dir string) (*TodoChange, error) { return createTodo(dir, "") }

// createTodo は NewTodo のあとに rows を続けた TODO.md を作り、git add する。もうあれば何も書かない。
func createTodo(dir, rows string) (*TodoChange, error) {
	for _, name := range todoNames {
		file := filepath.Join(dir, name)
		if _, err := os.Lstat(file); err == nil {
			return nil, fmt.Errorf(lang.T("TODO.md がもうあるので、作りませんでした: %s", "TODO.md already exists, so nothing was written: %s"), file)
		}
	}
	c := &TodoChange{File: filepath.Join(dir, todoNames[0]), after: []byte(NewTodo() + rows), created: true}
	f, err := os.OpenFile(c.File, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(c.after)
	if err := errors.Join(err, f.Close()); err != nil {
		os.Remove(c.File)
		return nil, err
	}
	c.Added, c.Note = addTodo(c.File)
	return c, nil
}

// row は p に足す行と、その文。
func (p todoPlace) row(text TodoText) (string, TodoText, error) {
	text, err := rowText(text, p.TodoFields)
	if err != nil {
		return "", text, err
	}
	cells := make([]string, p.cells)
	cells[0] = "⬜"
	for i, s := range map[int]string{p.cols.title: text.Title, p.cols.detail: text.Detail, p.cols.docs: text.Docs} {
		if i >= 0 {
			cells[i] = s
		}
	}
	line := "|"
	for _, c := range cells {
		if c != "" {
			line += " " + c
		}
		line += " |"
	}
	return line, text, nil
}

// AddTodo は課題を足す。at は足す所(Todo.Sections の番号)で、place はその中身。
func AddTodo(file string, at int, place TodoPlace, text TodoText) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		if at < 0 || at >= len(d.places) || d.places[at].TodoPlace != place {
			return nil, errTodoChanged()
		}
		p := d.places[at]
		if p.cells > 0 {
			line, text, err := p.row(text)
			if err != nil {
				return nil, err
			}
			return &todoPatch{at: p.at, end: p.at, text: text, open: true, lines: []string{line}}, nil
		}
		text, err := boxText(text)
		if err != nil {
			return nil, err
		}
		return &todoPatch{at: p.at, end: p.at, text: text, open: true, lines: boxLines(p.bullet+"[ ] ", text, indentText(p.bullet)+"  ")}, nil
	})
}

// SetTodo は課題の文と、作業中かを書き換える。変わった欄だけを書き、ほかの欄は変えない。作業中をやめると ⬜ に戻す。
func SetTodo(file string, ref TodoRef, edit TodoEdit) (*TodoChange, error) {
	text := edit.TodoText
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		if edit.Doing != nil && !(e.row && e.open) { // 書いている間に表ではなくなった
			return nil, errTodoChanged()
		}
		l := lineText(d.lines[e.at])
		if e.row {
			if text, err = rowText(text, e.fields()); err != nil {
				return nil, err
			}
			for _, c := range []struct {
				at       int
				old, new string
			}{{e.cols.title, e.text.Title, text.Title}, {e.cols.detail, e.text.Detail, text.Detail}, {e.cols.docs, e.text.Docs, text.Docs}} {
				if c.old != c.new {
					l = setCell(l, c.at, c.new)
				}
			}
			if edit.Doing != nil && *edit.Doing != e.doing {
				mark := "⬜"
				if *edit.Doing {
					mark = doingMark
				}
				l = setCell(l, 0, mark)
			}
			return &todoPatch{at: e.at, end: e.end, text: text, open: e.open, lines: []string{l}}, nil
		}
		if text, err = boxText(text); err != nil {
			return nil, err
		}
		m := checkRe.FindStringSubmatchIndex(l)
		old, prefix := d.boxText(*e, l[m[4]:m[5]])
		if old, err := boxText(old); err == nil && old == text {
			return nil, nil
		}
		return &todoPatch{at: e.at, end: e.end, text: text, open: e.open, lines: boxLines(l[:m[4]], text, prefix)}, nil
	})
}

// setCell は表の行 l の i 番目の欄を s にする。欄が足りなければ増やす。
func setCell(l string, i int, s string) string {
	cells := splitCells(l)
	if i >= len(cells) {
		l = strings.TrimRight(l, " \t")
		if n := len(cells); cells[n-1][1] == len(l) { // 最後の | が無い
			l += " |"
		}
		return l + strings.Repeat(" |", i-len(cells)) + " " + s + " |"
	}
	from, to := cells[i][0], cells[i][1]
	if from == to || s == "" { // 空の欄にする、または空の欄に書く
		from = strings.LastIndex(l[:from], "|") + 1
		to += len(l[to:]) - len(strings.TrimLeft(l[to:], " \t"))
		if s = " " + s; s != " " {
			s += " "
		}
	}
	return l[:from] + s + l[to:]
}

// FinishTodo は課題を済みにする。印を ✅ か [x] に変えるだけで、行は残す。
func FinishTodo(file string, ref TodoRef) (*TodoChange, error) { return markTodo(file, ref, false) }

// ReopenTodo は済みの課題を、終わっていないものに戻す。
func ReopenTodo(file string, ref TodoRef) (*TodoChange, error) { return markTodo(file, ref, true) }

func markTodo(file string, ref TodoRef, open bool) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		re, mark := checkRe, "x"
		if e.row {
			re, mark = rowRe, "✅"
		}
		if open {
			if mark = " "; e.row {
				mark = "⬜"
			}
		}
		l := lineText(d.lines[e.at])
		m := re.FindStringSubmatchIndex(l)
		return &todoPatch{at: e.at, end: e.at + 1, text: e.text, open: open, lines: []string{l[:m[2]] + mark + l[m[3]:]}}, nil
	})
}

// RemoveTodo は課題を消す。チェックボックスは、続きの行も消す。
func RemoveTodo(file string, ref TodoRef) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		if e.nested {
			return nil, errors.New(lang.T("中に別の課題があるので消せません。TODO.md をエディタで直してください", "This has other to-dos inside it. Edit TODO.md in an editor to delete it"))
		}
		return &todoPatch{at: e.at, end: e.end}, nil
	})
}

// Undo は書き換える前に戻す。新しく作ったものなら、git add も取り消して消す。書き換えたあとで何か変わっていたら戻さない。
func (c *TodoChange) Undo() error {
	if c.created {
		if b, err := os.ReadFile(c.File); err != nil {
			return err
		} else if !bytes.Equal(b, c.after) {
			return errTodoChanged()
		}
		if c.Added {
			if err := unaddTodo(c.File); err != nil {
				return err
			}
		}
		return os.Remove(c.File)
	}
	return replaceTodo(c.File, c.after, c.before)
}

// todoPatch は lines の at から end の前までを、lines に替える。
type todoPatch struct {
	at, end int
	lines   []string // 改行は含まない。空なら消すだけ
	text    TodoText // 替えたあとに読めるはずの文。チェックボックスは Title だけを見る
	open    bool
}

func openTodo(file string) (*todoDoc, []byte, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	if !utf8.Valid(b) {
		return nil, nil, errors.New(lang.T("TODO.md が UTF-8 ではないので、書き換えられません", "TODO.md is not UTF-8, so it can't be edited here"))
	}
	return readTodo(b), b, nil
}

// find は ref の指す課題。上の行が増えるなどして場所がずれていても、同じ中身のものが1つだけなら見つける。
func (d *todoDoc) find(ref TodoRef) (*todoEntry, error) {
	var found []*todoEntry
	for i := range d.marked {
		if e := &d.marked[i]; ref.Key != "" && e.key == ref.Key {
			if e.at == ref.Line-1 {
				return e, nil
			}
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return nil, errTodoChanged()
	}
	return found[0], nil
}

// boxText は、1行目の文が title のチェックボックスの文と、続きの行の字下げ。詳細からは字下げを除く。
func (d *todoDoc) boxText(e todoEntry, title string) (text TodoText, prefix string) {
	rest := d.lines[e.at+1 : e.end]
	first := true
	for _, l := range rest {
		if strings.TrimSpace(l) == "" {
			continue
		}
		in := indentText(l)
		if first {
			prefix, first = in, false
		}
		for !strings.HasPrefix(in, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	var out []string
	for _, l := range rest {
		out = append(out, strings.TrimPrefix(lineText(l), prefix))
	}
	if prefix == "" {
		prefix = indentText(d.lines[e.at]) + "  "
	}
	return TodoText{Title: title, Detail: strings.Join(out, "\n")}, prefix
}

func indentText(l string) string { return l[:len(l)-len(strings.TrimLeft(l, " \t"))] }

// boxLines はチェックボックスの行。詳細は prefix で字下げする。
func boxLines(head string, text TodoText, prefix string) []string {
	out := []string{head + text.Title}
	if text.Detail == "" {
		return out
	}
	for _, l := range strings.Split(text.Detail, "\n") {
		if strings.TrimSpace(l) == "" {
			out = append(out, "")
		} else {
			out = append(out, prefix+l)
		}
	}
	return out
}

func errNoText() error {
	return errors.New(lang.T("課題を書いてください", "Enter a to-do"))
}

// rowText は表の欄に入る形にする。どの欄も1行にし、| は区切りにならないようにする。
func rowText(t TodoText, has TodoFields) (TodoText, error) {
	t = TodoText{cellText(t.Title), cellText(t.Detail), cellText(t.Docs)}
	switch {
	case t.Title == "":
		return t, errNoText()
	case t.Detail != "" && !has.HasDetail, t.Docs != "" && !has.HasDocs: // 書いている間に列が無くなった
		return t, errTodoChanged()
	}
	return t, nil
}

func cellText(s string) string {
	s = strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			b.WriteByte(s[i])
			i++
		case s[i] == '|':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// boxText はチェックボックスの文にする。資料の欄は無い。
func boxText(t TodoText) (TodoText, error) {
	r := strings.NewReplacer("\r\n", "\n", "\r", "\n")
	t.Title = strings.TrimSpace(strings.ReplaceAll(r.Replace(t.Title), "\n", " "))
	t.Detail = strings.TrimRight(r.Replace(t.Detail), " \t\n")
	switch {
	case t.Title == "":
		return t, errNoText()
	case strings.TrimSpace(t.Docs) != "":
		return t, errTodoChanged()
	}
	return t, nil
}

// editTodo は file を読み直して書き換える。何も変わらなければ、書かずに nil を返す。
func editTodo(file string, edit func(*todoDoc) (*todoPatch, error)) (*TodoChange, error) {
	d, before, err := openTodo(file)
	if err != nil {
		return nil, err
	}
	p, err := edit(d)
	if err != nil || p == nil {
		return nil, err
	}
	after := d.apply(p)
	if bytes.Equal(before, after) {
		return nil, nil
	}
	if !d.keeps(p, readTodo(after)) {
		return nil, errors.New(lang.T("この書き方だと TODO.md の課題を正しく読めなくなるので、書き換えませんでした", "That text would break how TODO.md is read, so nothing was written"))
	}
	if err := replaceTodo(file, before, after); err != nil {
		return nil, err
	}
	return &TodoChange{File: file, before: before, after: after}, nil
}

func ending(l string) string { return l[len(lineText(l)):] }

func (d *todoDoc) apply(p *todoPatch) []byte {
	nl := "\n"
	if strings.HasSuffix(d.lines[0], "\r\n") {
		nl = "\r\n"
	}
	lines := slices.Clone(d.lines)
	var in []string
	for i, l := range p.lines {
		end := nl
		switch old := lines[p.at:p.end]; {
		case len(old) == 0: // 足す
			if p.at > 0 {
				if e := ending(lines[p.at-1]); e != "" {
					end = e
				} else { // 最後の行に改行が無ければ、足した行のほうを改行の無い行にする
					lines[p.at-1] += nl
					end = ""
				}
			}
		case i == len(p.lines)-1:
			end = ending(old[len(old)-1])
		case i < len(old) && ending(old[i]) != "":
			end = ending(old[i])
		}
		in = append(in, l+end)
	}
	return []byte(strings.Join(slices.Concat(lines[:p.at], in, lines[p.end:]), ""))
}

// keeps は、p で書き換えた next で、ほかの課題が変わらず、書き換えた課題も思ったとおりに読めるか。
func (d *todoDoc) keeps(p *todoPatch, next *todoDoc) bool {
	split := func(x *todoDoc, at, end int) (in []todoEntry, others []string) {
		for _, e := range x.marked {
			if e.at >= at && e.at < end {
				in = append(in, e)
			} else {
				others = append(others, fmt.Sprint(e.open, e.key))
			}
		}
		return
	}
	_, before := split(d, p.at, p.end)
	in, after := split(next, p.at, p.at+len(p.lines))
	if !slices.Equal(before, after) {
		return false
	}
	if len(p.lines) == 0 {
		return len(in) == 0
	}
	if len(in) != 1 || in[0].at != p.at || in[0].open != p.open {
		return false
	}
	if in[0].row {
		return in[0].text == p.text
	}
	return strings.TrimSpace(in[0].text.Title) == strings.TrimSpace(p.text.Title)
}

// replaceTodo は、file が before のままなら after に置き換える。途中で止まっても、欠けたファイルは残らない。
func replaceTodo(file string, before, after []byte) error {
	file, err := filepath.EvalSymlinks(file) // リンクなら、指している先を書き換える
	if err != nil {
		return err
	}
	fi, err := os.Stat(file)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".TODO.md.*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(after)
	if err := errors.Join(err, f.Close(), os.Chmod(f.Name(), fi.Mode().Perm())); err != nil {
		return err
	}
	// 置き換える直前にもう一度見る
	if b, err := os.ReadFile(file); err != nil {
		return err
	} else if !bytes.Equal(b, before) {
		return errTodoChanged()
	}
	return os.Rename(f.Name(), file)
}
