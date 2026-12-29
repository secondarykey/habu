package api

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func openerIDs(s Settings) string {
	var ids []string
	for _, o := range s.Openers {
		ids = append(ids, o.ID)
	}
	return strings.Join(ids, " ")
}

// 「開く」ボタンを足し、並べ替え、外せて、残ること。足したものはそのプログラムで開くこと
func TestOpeners(t *testing.T) {
	data, cache := newData(t), t.TempDir()
	program := filepath.Join(t.TempDir(), "my editor")
	var ran []string
	open := func() *App {
		t.Helper()
		a, err := New(Options{Data: data, Cache: cache, Open: func(string) error { return nil }, Run: func(p, args, dir string) error {
			ran = []string{p, args, filepath.Base(dir)}
			return nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	if _, err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got := openerIDs(a.Settings()); got != "claude code folder terminal" {
		t.Fatalf("はじめ: %s", got)
	}

	s := a.Settings()
	s.Openers = []Opener{{ID: OpenFolder}, {Name: " Editor ", Program: `"` + program + `"`, Args: " -n {dir} "}, {ID: OpenFolder}, {ID: OpenClaude}, {Name: "x", Program: "x"}}
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, a := range []*App{a, open()} {
		if got := openerIDs(a.Settings()); got != "folder 1 claude 2" {
			t.Fatalf("変えたあと: %s", got)
		}
	}
	if err := a.Open("Tools/foo", "1"); err != nil || !slices.Equal(ran, []string{program, "-n {dir}", "foo"}) {
		t.Errorf("%q, %v", ran, err)
	}

	// 番号は、残っているものと重ならない
	s = a.Settings()
	s.Openers = []Opener{{Name: "y", Program: "y"}, s.Openers[1]}
	if _, err := a.SaveSettings(s); err != nil || openerIDs(a.Settings()) != "2 1" {
		t.Errorf("%s, %v", openerIDs(a.Settings()), err)
	}

	// 使えないものは断り、前のものが残る
	for _, o := range []Opener{{Program: "x"}, {Name: "x"}, {Name: "x", Program: `sub/x`}, {Name: "x", Program: "x", Args: `"{dir}`}} {
		if _, err := a.SaveSettings(Settings{Openers: []Opener{o}}); err == nil || openerIDs(a.Settings()) != "2 1" {
			t.Errorf("%+v: %s, %v", o, openerIDs(a.Settings()), err)
		}
	}

	// 全部外してもよい。はじめの並びに戻したら、ファイルには書かない
	if _, err := a.SaveSettings(Settings{Openers: []Opener{}}); err != nil || openerIDs(open().Settings()) != "" {
		t.Errorf("%s, %v", openerIDs(open().Settings()), err)
	}
	if _, err := a.SaveSettings(Settings{Openers: defaultOpeners()}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(data, SettingsFile)); !strings.Contains(string(b), `"openers":null`) {
		t.Errorf("%s", b)
	}

	// ファイルに使えないものがあれば、それだけを除く
	write(t, filepath.Join(data, SettingsFile), `{"theme":"dark","openers":[{"id":"code"},{"id":"1","name":"x"}]}`)
	if s := open().Settings(); openerIDs(s) != "code" || s.Theme != "dark" {
		t.Errorf("%+v", s)
	}
}

// アイコンは、番号が同じでもプログラムが違えば取り直し、取れないものは入れないこと
func TestOpenerIcons(t *testing.T) {
	a := newApp(t, t.TempDir(), newData(t), nil)
	if got := a.OpenerIcons(); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	n := 0
	a.opt.Icon = func(id, program string) ([]byte, error) {
		n++
		if id == OpenCode {
			return nil, os.ErrNotExist
		}
		return []byte(id + program), nil
	}
	want := func(calls int, icons map[string]string) {
		t.Helper()
		if got := a.OpenerIcons(); n != calls || !maps.Equal(got, icons) {
			t.Errorf("%d 回, %v", n, got)
		}
	}
	set := func(program string) {
		t.Helper()
		if _, err := a.SaveSettings(Settings{Openers: []Opener{{ID: OpenCode}, {ID: "1", Name: "x", Program: program}}}); err != nil {
			t.Fatal(err)
		}
	}
	const head = "data:image/png;base64,"
	set("a")
	want(2, map[string]string{"1": head + "MWE="})
	want(3, map[string]string{"1": head + "MWE="}) // 取れなかったものだけ、もう一度試す
	set("b")
	want(5, map[string]string{"1": head + "MWI="})
}

func TestFillArgs(t *testing.T) {
	for _, x := range [][3]string{
		{`{dir}`, `C:\a b`, `"C:\a b"`},
		{`-n "{dir}" -x`, `C:\a b`, `-n "C:\a b" -x`},
		{`--cd={dir}`, `C:\a&b`, `--cd="C:\a&b"`},
		{`"{dir}\src" {dir}`, `C:\a`, `"C:\a\src" "C:\a"`},
		{`{dir} "{dir}"`, `D:\`, `"D:\\" "D:\\"`},
		{`-n`, `C:\a`, `-n`},
		{``, `C:\a`, ``},
	} {
		if got := FillArgs(x[0], x[1]); got != x[2] {
			t.Errorf("%s: %s", x[0], got)
		}
	}
}
