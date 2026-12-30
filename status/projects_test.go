package status

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func dirs(t *testing.T, base string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(n)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ids(t *testing.T, data string) string {
	t.Helper()
	ps, err := ReadProjects(data)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range ps {
		out = append(out, p.ID())
	}
	return strings.Join(out, " ")
}

// 登録・変更・削除と、書いたことが残ること
func TestEditProjects(t *testing.T) {
	base, data := t.TempDir(), filepath.Join(t.TempDir(), "まだ無い")
	dirs(t, base, "shop", "notes", "x", "moved")
	d := func(s string) string { return filepath.Join(base, s) }
	write(t, filepath.Join(d("shop"), "README.md"), "# shop\n\nお店の管理。\n")
	if got := ids(t, data); got != "" {
		t.Fatalf("ファイルが無いとき: %q", got)
	}
	added, err := AddProjects(data, []Project{
		{Cat: "Apps", Name: "shop", Dir: d("shop")},
		{Cat: "Projects", Name: "notes", Dir: d("notes"), State: "公開中"},
		{Cat: " apps ", Name: "x = #1", Dir: d("x")}, // グループの大文字小文字は、前からあるほうに合わせる
	})
	if err != nil || len(added) != 3 || added[2].ID() != "Apps/x = #1" {
		t.Fatalf("%+v, %v", added, err)
	}
	if p := added[0]; p.State != "開発中" || p.Summary != "お店の管理。" {
		t.Errorf("初めの値: %+v", p)
	}
	if added[1].State != "公開中" {
		t.Errorf("渡した状態が変わった: %+v", added[1])
	}

	want := Project{Cat: "Apps", Name: "shop2", Dir: d("moved"), State: "保守", Summary: `<a> "b" | c`, Release: "https://example.com/?a=1&b=2", Memo: "1行目\n2行目"}
	if got, err := EditProject(data, "Apps/shop", d("shop"), want); err != nil || got != want {
		t.Fatalf("%+v, %v", got, err)
	}
	if ps, _ := ReadProjects(data); ps[0] != want {
		t.Errorf("読み直すと違う: %+v", ps[0])
	}
	if got := ids(t, data); got != "Apps/shop2 Projects/notes Apps/x = #1" {
		t.Errorf("同じグループの中で変えたら、並びが変わった: %s", got)
	}

	// お気に入りは、名前などを変えても残る
	if err := SetFavorite(data, "Apps/shop2", d("moved"), true); err != nil {
		t.Fatal(err)
	}
	if got, err := EditProject(data, "Apps/shop2", d("moved"), want); err != nil || !got.Favorite {
		t.Errorf("書き換えたら、お気に入りが外れた: %+v, %v", got, err)
	}
	if err := SetFavorite(data, "Apps/shop2", d("moved"), false); err != nil {
		t.Fatal(err)
	}
	if ps, _ := ReadProjects(data); ps[0] != want {
		t.Errorf("お気に入りを外したら、ほかも変わった: %+v", ps[0])
	}

	before := read(t, filepath.Join(data, ProjectsFile))
	if err := RemoveProject(data, "Apps/x = #1", d("x")); err != nil {
		t.Fatal(err)
	}
	if got := ids(t, data); got != "Apps/shop2 Projects/notes" {
		t.Errorf("外したあと: %s", got)
	}
	if read(t, filepath.Join(data, ProjectsFile+".bak")) != before {
		t.Error("前の中身が残っていない")
	}
	if _, err := os.Stat(d("x")); err != nil {
		t.Error(err)
	}
}

func TestEditProjectsRefuses(t *testing.T) {
	base, data := t.TempDir(), t.TempDir()
	dirs(t, base, "shop", "notes", "new", "new2")
	d := func(s string) string { return filepath.Join(base, s) }
	shop, notes := Project{Cat: "Apps", Name: "shop", Dir: d("shop")}, Project{Cat: "Projects", Name: "notes", Dir: d("notes")}
	if _, err := AddProjects(data, []Project{shop, notes}); err != nil {
		t.Fatal(err)
	}
	p := func(cat, name, dir string) Project { return Project{Cat: cat, Name: name, Dir: d(dir)} }
	add := func(ps ...Project) func() error {
		return func() error { _, err := AddProjects(data, ps); return err }
	}
	edit := func(id, dir string, next Project) func() error {
		return func() error { _, err := EditProject(data, id, d(dir), next); return err }
	}
	before := read(t, filepath.Join(data, ProjectsFile))
	for name, f := range map[string]func() error{
		"もう登録してあるフォルダ":     add(p("X", "bar", "shop")),
		"同じグループの同じ名前":      add(p("apps", "SHOP", "new")),
		"無いフォルダ":           add(p("X", "none", "none")),
		"グループが無い":          add(p(" ", "new", "new")),
		"名前が無い":            add(p("X", "", "new")),
		"区切りの文字":           add(p("X/Y", "new", "new")),
		"ドライブから書いていないパス":   add(Project{Cat: "X", Name: "new", Dir: "."}),
		"2つ目が足せないときの1つ目":   add(p("X", "new", "new"), p("X", "new", "new2")),
		"変えた先に同じ名前がある":     edit("Apps/shop", "shop", p("Projects", "notes", "shop")),
		"変えた先のフォルダが登録済み":   edit("Apps/shop", "shop", p("Apps", "shop", "notes")),
		"変えた先のフォルダが無い":     edit("Apps/shop", "shop", p("Apps", "shop", "none")),
		"ほかで書き換えられたものを変える": edit("Apps/old", "shop", p("X", "shop", "shop")),
		"登録していないものをお気に入りに": func() error { return SetFavorite(data, "Apps/old", d("shop"), true) },
		"ほかで書き換えられたものを外す":  func() error { return RemoveProject(data, "Apps/shop", d("new")) },
	} {
		if err := f(); err == nil {
			t.Errorf("%s: できてしまった", name)
		}
		if got := read(t, filepath.Join(data, ProjectsFile)); got != before {
			t.Fatalf("%s: 断ったのに書き換えた: %q", name, got)
		}
	}
}

// 読めないファイルは、空とみなして上書きしないこと
func TestReadProjectsProblems(t *testing.T) {
	base := t.TempDir()
	dirs(t, base, "a")
	a := strings.ReplaceAll(filepath.Join(base, "a"), `\`, `\\`)
	for name, s := range map[string]string{
		"途中で切れた":  `{"version":1,"projects":[{"category":"X"`,
		"空のファイル":  ``,
		"新しい版":    `{"version":2,"projects":[]}`,
		"同じフォルダ":  `{"version":1,"projects":[{"category":"X","name":"a","dir":"` + a + `"},{"category":"X","name":"b","dir":"` + a + `"}]}`,
		"名前が無い":   `{"version":1,"projects":[{"category":"X","dir":"` + a + `"}]}`,
		"相対のフォルダ": `{"version":1,"projects":[{"category":"X","name":"a","dir":"a"}]}`,
	} {
		data := t.TempDir()
		write(t, filepath.Join(data, ProjectsFile), s)
		if ps, err := ReadProjects(data); err == nil || ps != nil {
			t.Errorf("%s: %+v, %v", name, ps, err)
		}
		if _, err := AddProjects(data, []Project{{Cat: "Y", Name: "y", Dir: base}}); err == nil {
			t.Errorf("%s: 登録できてしまった", name)
		}
		if got := read(t, filepath.Join(data, ProjectsFile)); got != s {
			t.Errorf("%s: 書き換えた: %s", name, got)
		}
	}
}

// フォルダが見つからないアプリがあっても止まらず、書いたことが残って、直せること
func TestLoadMissing(t *testing.T) {
	data, base := t.TempDir(), t.TempDir()
	dirs(t, base, "a", "gone", "found")
	d := func(s string) string { return filepath.Join(base, s) }
	gone := Project{Cat: "X", Name: "gone", Dir: d("gone"), State: "保守", Memo: "大事"}
	if _, err := AddProjects(data, []Project{gone, {Cat: "X", Name: "a", Dir: d("a")}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d("gone")); err != nil {
		t.Fatal(err)
	}
	apps, err := Load(data)
	if err != nil || len(apps) != 2 {
		t.Fatalf("%v, %v", names(apps), err)
	}
	r := NewReport(data, apps)
	i := slices.IndexFunc(r.Apps, func(s *AppStatus) bool { return s.Name == "X/gone" })
	if s := r.Apps[i]; s.Group != Error || s.Error == "" || s.State != "保守" || s.Memo != "大事" {
		t.Errorf("%+v", s)
	}
	gone.Memo = "見つからなくても書ける"
	if _, err := EditProject(data, "X/gone", d("gone"), gone); err != nil {
		t.Error(err)
	}
	gone.Dir = d("found")
	if _, err := EditProject(data, "X/gone", d("gone"), gone); err != nil {
		t.Error(err)
	}
}
