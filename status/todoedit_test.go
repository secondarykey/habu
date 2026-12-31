package status

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/secondarykey/habu/lang"
)

const table = "# TODO\n\n状態: ⬜ 未着手 / 🔧 作業中\n\n| | 課題 | 資料 |\n|---|---|---|\n| ⬜ | 一つ目 | [資料](a.md) |\n| 🔧 | `a\\|b` を直す | |\n| ✅ | 終わった | |\n"

const boxes = `# TODO

## 画面

- [ ] 一つ目
      続きの行
        さらに下げた行

      空行のあとの続き
- [x] 終わった
- [ ] 親
  - [ ] 子

ふつうの文

## 裏側

* [ ] 別の印
字下げしていない続き
`

// todoFile は body の TODO.md を作る。CRLF の形でも同じに動くことを確かめるために、改行を選べる。
func todoFile(t *testing.T, body, nl string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "TODO.md")
	write(t, file, strings.ReplaceAll(body, "\n", nl))
	return file
}

// refOf は、文が text で始まる開いている課題を指す。
func refOf(t *testing.T, file, text string) TodoRef {
	t.Helper()
	var f TodoFile
	parseTodo(file, &f)
	for _, it := range f.Items {
		if strings.HasPrefix(it.Text, text) {
			return TodoRef{it.Line, it.Key}
		}
	}
	t.Fatalf("%q がありません: %+v", text, f.Items)
	return TodoRef{}
}

// 触った行だけが変わり、元に戻せること
func TestEditTodo(t *testing.T) {
	set := func(text string) func(string, TodoRef) (*TodoChange, error) {
		return func(f string, r TodoRef) (*TodoChange, error) { return SetTodo(f, r, TodoEdit{TodoText: lines(text)}) }
	}
	fields := func(title, detail, docs string) func(string, TodoRef) (*TodoChange, error) {
		return func(f string, r TodoRef) (*TodoChange, error) {
			return SetTodo(f, r, TodoEdit{TodoText: TodoText{title, detail, docs}})
		}
	}
	mark := func(title string, doing bool) func(string, TodoRef) (*TodoChange, error) {
		return func(f string, r TodoRef) (*TodoChange, error) {
			return SetTodo(f, r, TodoEdit{TodoText{Title: title, Docs: "[資料](a.md)"}, &doing})
		}
	}
	paused := strings.Replace(table, "⬜ | 一", "🟡 | 一", 1)
	drop := strings.Replace(table, "作業中", "作業中(済んだら行を消す)", 1) // 決まりがあっても消さない
	for _, c := range []struct {
		name, body, item string
		edit             func(string, TodoRef) (*TodoChange, error)
		old, new         string // body の old が new になる
	}{
		{"表の文", table, "一つ目", fields(" 二行に\n書いた|文 ", "", "[資料](a.md)"), "一つ目", `二行に 書いた\|文`},
		{"もう逃がしてある |", table, "`a", set(`c\|d`), "`a\\|b` を直す", `c\|d`},
		{"作業中に", table, "一つ目", mark("一つ目", true), "| ⬜ | 一つ目", "| 🔧 | 一つ目"},
		{"文も変えて作業中に", table, "一つ目", mark("変えた", true), "| ⬜ | 一つ目", "| 🔧 | 変えた"},
		{"作業中をやめる", strings.Replace(table, "⬜ | 一", "🔧 | 一", 1), "一つ目", mark("一つ目", false), "| 🔧 | 一つ目", "| ⬜ | 一つ目"},
		{"作業中でない別の印は残す", paused, "一つ目", mark("変えた", false), "| 🟡 | 一つ目", "| 🟡 | 変えた"},
		{"表を済みに", table, "一つ目", FinishTodo, "| ⬜ | 一つ目", "| ✅ | 一つ目"},
		{"済んだら消す表も済みに", drop, "一つ目", FinishTodo, "| ⬜ | 一つ目", "| ✅ | 一つ目"},
		{"表の行を消す", table, "`a", RemoveTodo, "| 🔧 | `a\\|b` を直す | |\n", ""},
		{"続きのある文", boxes, "一つ目", set("変えた\n続き\n\n  下げた"), "一つ目\n      続きの行\n        さらに下げた行\n\n      空行のあとの続き", "変えた\n      続き\n\n        下げた"},
		{"続きを足す", boxes, "子", set("子\n続き"), "  - [ ] 子\n", "  - [ ] 子\n    続き\n"},
		{"チェックを付ける", boxes, "親", FinishTodo, "- [ ] 親", "- [x] 親"},
		{"続きごと消す", boxes, "一つ目", RemoveTodo, "- [ ] 一つ目\n      続きの行\n        さらに下げた行\n\n      空行のあとの続き\n", ""},
		{"字下げの無い続きごと消す", boxes, "別の印", RemoveTodo, "* [ ] 別の印\n字下げしていない続き\n", ""},
	} {
		for _, nl := range []string{"\n", "\r\n"} {
			file := todoFile(t, c.body, nl)
			before := read(t, file)
			change, err := c.edit(file, refOf(t, file, c.item))
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
				continue
			}
			want := strings.ReplaceAll(strings.Replace(c.body, c.old, c.new, 1), "\n", nl)
			if got := read(t, file); got != want {
				t.Errorf("%s:\n%q\n%q", c.name, got, want)
			}
			if err := change.Undo(); err != nil || read(t, file) != before {
				t.Errorf("%s: 元に戻らない: %v", c.name, err)
			}
			if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".TODO*")); len(left) > 0 {
				t.Errorf("%s: 途中のファイルが残った: %v", c.name, left)
			}
		}
	}
}

func TestAddTodo(t *testing.T) {
	head := "| | 課題 | 資料 |\n|---|---|---|\n"
	two := "## 前\n\n" + head + "| ⬜ | あ | |\n\n## 後\n\n" + head + "\n終わりの文\n"
	for _, c := range []struct {
		name, body string
		places     []string
		at         int
		text, want string
	}{
		{"表の最後", table, []string{"TODO"}, 0, "足す|もの", table + "| ⬜ | 足す\\|もの | |\n"},
		{"最後に改行が無い", strings.TrimSuffix(table, "\n"), []string{"TODO"}, 0, "足す", table + "| ⬜ | 足す | |"},
		{"見出しごとの表", two, []string{"前", "後"}, 0, "い", strings.Replace(two, "あ | |\n", "あ | |\n| ⬜ | い | |\n", 1)},
		{"行の無い表", two, []string{"前", "後"}, 1, "い", strings.Replace(two, "\n終わり", "| ⬜ | い | |\n\n終わり", 1)},
		{"子のあと", boxes, []string{"画面", "裏側"}, 0, "足す\n続き", strings.Replace(boxes, "] 子\n", "] 子\n- [ ] 足す\n  続き\n", 1)},
		{"印の形を合わせる", boxes, []string{"画面", "裏側"}, 1, "足す", boxes + "* [ ] 足す\n"},
	} {
		for _, nl := range []string{"\n", "\r\n"} {
			file := todoFile(t, c.body, nl)
			var f TodoFile
			parseTodo(file, &f)
			if got := titles(f.Places); !slices.Equal(got, c.places) {
				t.Errorf("%s: 足せる所 %q", c.name, got)
				continue
			}
			if _, err := AddTodo(file, c.at, f.Places[c.at], lines(c.text)); err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			if got, want := read(t, file), strings.ReplaceAll(c.want, "\n", nl); got != want {
				t.Errorf("%s:\n%q\n%q", c.name, got, want)
			}
		}
	}
	file := todoFile(t, table, "\n")
	place, x := TodoPlace{Title: "TODO", TodoFields: TodoFields{HasDocs: true}}, TodoText{Title: "x"}
	if _, err := AddTodo(file, 0, place, x); err != nil {
		t.Fatal(err)
	}
	write(t, file, table)
	for name, err := range map[string]error{
		"空の文":         second(AddTodo(file, 0, place, TodoText{Title: " \n"})),
		"無い所":         second(AddTodo(file, 1, place, x)),
		"見出しが違う所":     second(AddTodo(file, 0, TodoPlace{Title: "前", TodoFields: place.TodoFields}, x)),
		"詳細の列の無い所に詳細": second(AddTodo(file, 0, place, TodoText{Title: "x", Detail: "y"})),
	} {
		if err == nil {
			t.Errorf("%s に足せた", name)
		}
	}
	if read(t, file) != table {
		t.Error("断ったのに書き換えた")
	}
}

func titles(ps []TodoPlace) (out []string) {
	for _, p := range ps {
		out = append(out, p.Title)
	}
	return
}

// lines は1行目を課題、残りを詳細にする。
func lines(s string) TodoText {
	title, detail, _ := strings.Cut(s, "\n")
	return TodoText{Title: title, Detail: detail}
}

func second[T any](_ T, err error) error { return err }

func TestCreateTodo(t *testing.T) {
	t.Cleanup(func() { lang.Set(lang.Japanese) })
	for _, language := range []string{lang.Japanese, lang.English} {
		lang.Set(language)
		dir := t.TempDir()
		file := filepath.Join(dir, "TODO.md")
		if _, err := CreateTodo(dir, TodoText{Title: " "}); err == nil || isFile(file) {
			t.Error("空の課題で作った")
		}
		c, err := CreateTodo(dir, TodoText{"一つ目|の\n課題", "詳しく", "[a](b.md)"})
		if err != nil {
			t.Fatal(err)
		}
		if want := NewTodo() + "| ⬜ | 一つ目\\|の 課題 | 詳しく | [a](b.md) |\n"; read(t, file) != want {
			t.Errorf("%q", read(t, file))
		}
		// 作ったものに続けて足せること
		var f TodoFile
		if parseTodo(file, &f); f.Kind != "table" || len(f.Items) != 1 || len(f.Places) != 1 {
			t.Errorf("%s: %+v", language, f)
		}
		if _, err := CreateTodo(dir, lines("二つ目")); err == nil {
			t.Error("もうあるのに作った")
		}
		if err := c.Undo(); err != nil || isFile(file) {
			t.Errorf("元に戻らない: %v", err)
		}
		if c, err = CreateTodo(dir, lines("一つ目")); err != nil {
			t.Fatal(err)
		}
		write(t, file, read(t, file)+"書き足した\n")
		if err := c.Undo(); err == nil || !isFile(file) {
			t.Error("書き足したものを消した")
		}
	}
}

func isFile(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// 調べたあとでほかが書き換えたら、その課題は触らない。関係ない行が増えただけなら書き換える
func TestEditTodoChanged(t *testing.T) {
	file := todoFile(t, table, "\n")
	ref := refOf(t, file, "一つ目")

	moved := "前に足した行\n" + table
	write(t, file, moved)
	change, err := FinishTodo(file, ref)
	if err != nil || read(t, file) != strings.Replace(moved, "⬜ | 一", "✅ | 一", 1) {
		t.Fatalf("場所がずれただけ: %v\n%s", err, read(t, file))
	}

	now := read(t, file) + "書き足した行\n"
	write(t, file, now)
	if err := change.Undo(); err == nil || read(t, file) != now {
		t.Errorf("書き換えたあとで変わったのに戻した: %v", err)
	}

	for name, body := range map[string]string{
		"資料の欄が変わった": strings.Replace(table, "a.md", "b.md", 1),
		"済みになった":    strings.Replace(table, "⬜ | 一", "✅ | 一", 1),
		"消えた":       "# TODO\n",
		// どちらのことか分からない
		"同じ行が2つ":     strings.Replace(moved, "| ⬜ | 一つ目 | [資料](a.md) |\n", strings.Repeat("| ⬜ | 一つ目 | [資料](a.md) |\n", 2), 1) + "\n",
		"UTF-8 ではない": strings.Replace(table, "終わった", "\x8f\x49", 1),
	} {
		if name == "同じ行が2つ" {
			body = "もう1行\n" + body // 調べたときの行には、どちらも無い
		}
		write(t, file, body)
		for _, edit := range []func(string, TodoRef) (*TodoChange, error){FinishTodo, RemoveTodo,
			func(f string, r TodoRef) (*TodoChange, error) { return SetTodo(f, r, TodoEdit{TodoText: lines("x")}) }} {
			if _, err := edit(file, ref); err == nil {
				t.Errorf("%s のに書き換えた", name)
			}
		}
		if read(t, file) != body {
			t.Errorf("%s: 断ったのに書き換えた", name)
		}
	}
}

// ほかの課題を巻き込む書き換えは断る
func TestEditTodoRefuses(t *testing.T) {
	file := todoFile(t, boxes, "\n")
	for name, err := range map[string]error{
		"子のある課題を消す":   second(RemoveTodo(file, refOf(t, file, "親"))),
		"文に別の課題を書く":   second(SetTodo(file, refOf(t, file, "子"), TodoEdit{TodoText: lines("子\n- [ ] 孫")})),
		"閉じていない囲みを書く": second(SetTodo(file, refOf(t, file, "一つ目"), TodoEdit{TodoText: lines("一つ目\n```\nコード")})),
	} {
		if err == nil {
			t.Errorf("%s ことができた", name)
		}
	}
	// 文を変えなければ、何も書かない
	ref := refOf(t, file, "一つ目")
	text, err := TodoSource(file, ref)
	if want := lines("一つ目\n続きの行\n  さらに下げた行\n\n空行のあとの続き"); err != nil || text.TodoText != want || text.TodoFields != (TodoFields{HasDetail: true}) {
		t.Fatalf("%+v, %v", text, err)
	}
	if c, err := SetTodo(file, ref, text.TodoEdit); c != nil || err != nil {
		t.Errorf("%+v, %v", c, err)
	}
	// チェックボックスには作業中の印が無い
	doing := true
	if _, err := SetTodo(file, ref, TodoEdit{text.TodoText, &doing}); err == nil || text.Doing != nil {
		t.Errorf("チェックボックスを作業中にした: %+v", text)
	}
	if read(t, file) != boxes {
		t.Error("書き換えた")
	}
}

// 今の印が分かり、変えなければ何も書かないこと
func TestTodoDoing(t *testing.T) {
	file := todoFile(t, table, "\n")
	for item, want := range map[string]bool{"一つ目": false, "`a": true} {
		ref := refOf(t, file, item)
		x, err := TodoSource(file, ref)
		if err != nil || x.Doing == nil || *x.Doing != want {
			t.Fatalf("%s: %+v, %v", item, x, err)
		}
		if c, err := SetTodo(file, ref, x.TodoEdit); c != nil || err != nil {
			t.Errorf("%s: %+v, %v", item, c, err)
		}
	}
}

// リンクの TODO.md は、リンクのまま、指している先を書き換える
func TestEditTodoLink(t *testing.T) {
	file := todoFile(t, table, "\n")
	link := filepath.Join(t.TempDir(), "TODO.md")
	if err := os.Symlink(file, link); err != nil {
		t.Skip(err)
	}
	if _, err := FinishTodo(link, refOf(t, link, "一つ目")); err != nil {
		t.Fatal(err)
	}
	if !isLink(link) || read(t, file) == table {
		t.Error("リンクの先を書き換えていない")
	}
}

// 最後の課題が済んでも、見出しやただの箇条書きを課題と読まず、続けて足せること
func TestTodoEmptied(t *testing.T) {
	for name, body := range map[string]string{
		"チェックボックス": "# TODO\n\n## 1. 画面\n\n- [x] 終わった\n",
		"表":        "# TODO\n\n- 書き方の説明\n\n| | 課題 |\n|---|---|\n",
	} {
		var f TodoFile
		file := todoFile(t, body, "\n")
		if parseTodo(file, &f); len(f.Items) != 0 || len(f.Places) != 1 {
			t.Errorf("%s: %+v", name, f)
			continue
		}
		if _, err := AddTodo(file, 0, f.Places[0], lines("a|b")); err != nil {
			t.Error(err)
		}
		f = TodoFile{}
		parseTodo(file, &f)
		if len(f.Items) != 1 || !strings.HasPrefix(CleanText(f.Items[0].Text), "a") {
			t.Errorf("%s: %+v", name, f)
		}
	}
	// 印の列の無い、中身のある表は課題ではない
	if d := readTodo([]byte("| | 高さ |\n|---|---|\n| 足 | 10 |\n")); d.kind != "free" {
		t.Error(d.kind)
	}
}

const wide = "# TODO\n\n| | 課題 | 詳細 | 資料 |\n|---|---|---|---|\n| ⬜ | 一つ目 | 詳しい`a\\|b`話 | [資料](a.md) |\n| ⬜ | 二つ目 | | |\n| ⬜ | 短い行 |\n"

// 列は見出しの名前で見分け、変えた欄だけを書き換えること
func TestTodoColumns(t *testing.T) {
	file := todoFile(t, wide, "\n")
	var f TodoFile
	parseTodo(file, &f)
	if got := f.Items[0]; got.Text != "一つ目" || got.Detail != `詳しい`+"`a\\|b`"+`話` || got.Docs != "[資料](a.md)" {
		t.Errorf("%+v", got)
	}
	if got := docsText(f.Items[0].Docs); got != "資料(a.md)" {
		t.Error(got)
	}
	if f.Places[0].TodoFields != (TodoFields{true, true}) {
		t.Errorf("%+v", f.Places)
	}
	for _, c := range []struct {
		name, item string
		text       TodoText
		old, new   string
	}{
		{"詳細だけ", "一つ目", TodoText{"一つ目", "x|y\nz", "[資料](a.md)"}, "詳しい`a\\|b`話", `x\|y z`},
		{"詳細を消す", "一つ目", TodoText{"一つ目", "", "[資料](a.md)"}, "| 詳しい`a\\|b`話 |", "| |"},
		{"空の欄に書く", "二つ目", TodoText{"二つ目", "", "b.md"}, "二つ目 | | |", "二つ目 | | b.md |"},
		{"全部", "二つ目", TodoText{"に", "く", "さん"}, "二つ目 | | |", "に | く | さん |"},
		{"欄の足りない行", "短い行", TodoText{"短い行", "", "c"}, "短い行 |\n", "短い行 | | c |\n"},
	} {
		write(t, file, wide)
		if _, err := SetTodo(file, refOf(t, file, c.item), TodoEdit{TodoText: c.text}); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if got, want := read(t, file), strings.Replace(wide, c.old, c.new, 1); got != want {
			t.Errorf("%s:\n%s\n%s", c.name, got, want)
		}
	}
	write(t, file, wide)
	if _, err := AddTodo(file, 0, f.Places[0], TodoText{"足す", "", "d"}); err != nil || read(t, file) != wide+"| ⬜ | 足す | | d |\n" {
		t.Errorf("%v\n%s", err, read(t, file))
	}

	// 並びが違っても、知らない名前の列があっても読めること
	for head, want := range map[string]TodoText{
		"| | 資料 | 詳細 | 課題 |":           {"c", "b", "a"},
		"| | やりたいこと | 期限 | 資料 |":       {"a", "", "c"},
		"| | To-do | Details | Docs |": {"a", "b", "c"},
	} {
		d := readTodo([]byte(head + "\n|---|---|---|---|\n| ⬜ | a | b | c |\n"))
		if len(d.marked) != 1 || d.marked[0].text != want {
			t.Errorf("%s: %+v", head, d.marked)
		}
	}
}

// 済みにしたものは残り、戻すことも消すこともできる
func TestTodoDone(t *testing.T) {
	for name, body := range map[string]string{
		"表":        "| | a |\n|---|---|\n| 🔧 | 一つ目 |\n| ⏸ | 止めている |\n| ❌ | やらない |\n",
		"チェックボックス": "- [ ] 一つ目\n  続き\n- [X] やらない\n",
	} {
		file := todoFile(t, body, "\n")
		done := func() (out []TodoItem) {
			var f TodoFile
			parseTodo(file, &f)
			return f.Done
		}
		if d := done(); len(d) != 1 || d[0].Text != "やらない" {
			t.Fatalf("%s: %+v", name, d)
		}
		if _, err := FinishTodo(file, refOf(t, file, "一つ目")); err != nil {
			t.Fatal(name, err)
		}
		d := done()
		if len(d) != 2 || d[0].Text != "一つ目" || d[0].Mark != "✅" {
			t.Fatalf("%s: %+v", name, d)
		}
		one, no := TodoRef{d[0].Line, d[0].Key}, TodoRef{d[1].Line, d[1].Key}
		if _, err := RemoveTodo(file, no); err != nil || strings.Contains(read(t, file), "やらない") {
			t.Errorf("%s: 済みのものを消せない: %v", name, err)
		}
		if _, err := ReopenTodo(file, one); err != nil || len(done()) != 0 {
			t.Errorf("%s: 戻せない: %v", name, err)
		}
		refOf(t, file, "一つ目")
	}
}
