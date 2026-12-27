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

// TodoChange は書き換えた TODO.md。Undo で戻せる。
type TodoChange struct {
	File          string
	before, after []byte
	created       bool // ファイルを新しく作った
}

// errTodoChanged は、調べたあとで TODO.md が変わっていた。
func errTodoChanged() error {
	return errors.New(lang.T("TODO.md がほかで変わっていたので、書き換えませんでした", "TODO.md was changed elsewhere, so nothing was written"))
}

// TodoSource は課題の文を、書いてあるままの形で返す(SetTodo に渡す形)。
func TodoSource(file string, ref TodoRef) (string, error) {
	d, _, err := openTodo(file)
	if err != nil {
		return "", err
	}
	e, err := d.find(ref)
	if err != nil {
		return "", err
	}
	text, _ := d.source(*e)
	return text, nil
}

// NewTodo は、新しく作る TODO.md の、課題の前まで。書き方の決まりも入れておき、誰がどの道具で足しても同じ形になるようにする。
// habu-cli の rules.md にも同じ形を載せている。
func NewTodo() string {
	return lang.T(`# TODO

課題は下の表に1行ずつ書く。詳しい説明は表に書かず、資料の欄からリンクする。済んだら行を消す。

状態: ⬜ 未着手 / 🔧 作業中

| | 課題 | 資料 |
|---|---|---|
`, `# TODO

Write one to-do per row in the table below. Keep details out of the table and link to them in the Docs column. Delete the row when it is done.

Status: ⬜ Not started / 🔧 In progress

| | To-do | Docs |
|---|---|---|
`)
}

// CreateTodo は、TODO.md の無いフォルダ dir に、課題が1つ入った TODO.md を作る。
func CreateTodo(dir, text string) (*TodoChange, error) {
	text, err := rowText(text)
	if err != nil {
		return nil, err
	}
	return createTodo(dir, todoRow(text, 3)+"\n")
}

// CreateEmptyTodo は、TODO.md の無いフォルダ dir に、課題のまだ無い TODO.md を作り、そのパスを返す。
func CreateEmptyTodo(dir string) (string, error) {
	c, err := createTodo(dir, "")
	if err != nil {
		return "", err
	}
	return c.File, nil
}

// createTodo は NewTodo のあとに rows を続けた TODO.md を作る。もうあれば何も書かない。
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
	return c, nil
}

// todoRow は新しい課題の行。cells は列の数。
func todoRow(text string, cells int) string {
	return "| ⬜ | " + text + " |" + strings.Repeat(" |", cells-2)
}

// AddTodo は課題を足す。place は足す所(Todo.Places の番号)で、title はその見出し。
func AddTodo(file string, place int, title, text string) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		if place < 0 || place >= len(d.places) || d.places[place].title != title {
			return nil, errTodoChanged()
		}
		p := d.places[place]
		if p.cells > 0 {
			text, err := rowText(text)
			if err != nil {
				return nil, err
			}
			return &todoPatch{at: p.at, end: p.at, text: text, open: true,
				lines: []string{todoRow(text, p.cells)}}, nil
		}
		text, err := boxText(text)
		if err != nil {
			return nil, err
		}
		lines := indentRest(text, indentText(p.bullet)+"  ")
		return &todoPatch{at: p.at, end: p.at, text: lines[0], open: true, lines: append([]string{p.bullet + "[ ] " + lines[0]}, lines[1:]...)}, nil
	})
}

// SetTodo は課題の文を書き換える。印とほかの欄は変えない。
func SetTodo(file string, ref TodoRef, text string) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		old, prefix := d.source(*e)
		l := lineText(d.lines[e.at])
		if e.row {
			if text, err = rowText(text); err != nil {
				return nil, err
			}
			m := rowRe.FindStringSubmatchIndex(l)
			cell := text
			if m[4] == m[5] { // 空の欄
				cell = " " + text + " "
			}
			return &todoPatch{at: e.at, end: e.end, text: text, open: e.open, lines: []string{l[:m[4]] + cell + l[m[5]:]}}, nil
		}
		if text, err = boxText(text); err != nil {
			return nil, err
		}
		if text == strings.TrimRight(old, " \t\n") {
			return nil, nil
		}
		lines := indentRest(text, prefix)
		m := checkRe.FindStringSubmatchIndex(l)
		return &todoPatch{at: e.at, end: e.end, text: lines[0], open: e.open, lines: append([]string{l[:m[4]] + lines[0]}, lines[1:]...)}, nil
	})
}

// FinishTodo は課題を済みにする。済んだら行を消す決まりのファイルでは消し、ほかでは印だけを変える。
func FinishTodo(file string, ref TodoRef) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		if d.drop {
			return remove(e)
		}
		re, mark := checkRe, "x"
		if e.row {
			re, mark = rowRe, "✅"
		}
		l := lineText(d.lines[e.at])
		m := re.FindStringSubmatchIndex(l)
		return &todoPatch{at: e.at, end: e.at + 1, text: e.text, lines: []string{l[:m[2]] + mark + l[m[3]:]}}, nil
	})
}

// RemoveTodo は課題を消す。チェックボックスは、続きの行も消す。
func RemoveTodo(file string, ref TodoRef) (*TodoChange, error) {
	return editTodo(file, func(d *todoDoc) (*todoPatch, error) {
		e, err := d.find(ref)
		if err != nil {
			return nil, err
		}
		return remove(e)
	})
}

func remove(e *todoEntry) (*todoPatch, error) {
	if e.nested {
		return nil, errors.New(lang.T("中に別の課題があるので消せません。TODO.md を開いて直してください", "This has other to-dos inside it. Open TODO.md to delete it"))
	}
	return &todoPatch{at: e.at, end: e.end}, nil
}

// Undo は書き換える前に戻す。新しく作ったものなら消す。書き換えたあとで何か変わっていたら戻さない。
func (c *TodoChange) Undo() error {
	if c.created {
		if b, err := os.ReadFile(c.File); err != nil {
			return err
		} else if !bytes.Equal(b, c.after) {
			return errTodoChanged()
		}
		return os.Remove(c.File)
	}
	return replaceTodo(c.File, c.after, c.before)
}

// todoPatch は lines の at から end の前までを、lines に替える。
type todoPatch struct {
	at, end int
	lines   []string // 改行は含まない。空なら消すだけ
	text    string   // 替えたあとに読めるはずの、1行目の文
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
		if e := &d.marked[i]; e.open && ref.Key != "" && e.key == ref.Key {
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

// source は課題の文と、続きの行の字下げ。文の続きの行からは字下げを除く。
func (d *todoDoc) source(e todoEntry) (text, prefix string) {
	if e.row {
		return e.text, ""
	}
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
	out := []string{e.text}
	for _, l := range rest {
		out = append(out, strings.TrimPrefix(lineText(l), prefix))
	}
	if prefix == "" {
		prefix = indentText(d.lines[e.at]) + "  "
	}
	return strings.Join(out, "\n"), prefix
}

func indentText(l string) string { return l[:len(l)-len(strings.TrimLeft(l, " \t"))] }

// indentRest は text を行に分け、2行目からを字下げする。
func indentRest(text, prefix string) []string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		switch {
		case i == 0:
		case strings.TrimSpace(l) == "":
			lines[i] = ""
		default:
			lines[i] = prefix + l
		}
	}
	return lines
}

func errNoText() error {
	return errors.New(lang.T("課題を書いてください", "Enter a to-do"))
}

// rowText は表の欄に入る形にする。1行にし、| は区切りにならないようにする。
func rowText(s string) (string, error) {
	s = strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
	if s == "" {
		return "", errNoText()
	}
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
	return b.String(), nil
}

// boxText はチェックボックスの文にする。2行目からは続きの行になる。
func boxText(s string) (string, error) {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	s = strings.TrimLeft(strings.TrimRight(s, " \t\n"), " \t\n")
	if s == "" {
		return "", errNoText()
	}
	return s, nil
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
	return len(in) == 1 && in[0].at == p.at && in[0].open == p.open && in[0].text == p.text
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
