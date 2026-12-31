package api

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoc(t *testing.T) {
	data := newData(t)
	dir := filepath.Join(filepath.Dir(data), "tools", "foo")
	write(t, filepath.Join(dir, "README.md"), "# foo\n")
	write(t, filepath.Join(dir, "docs", "a b.svg"), "<svg/>")
	write(t, filepath.Join(dir, "run.bat"), "")
	write(t, filepath.Join(dir, "..", "out.png"), "外")

	var opened string
	a := newApp(t, t.TempDir(), data, func(s string) error { opened = s; return nil })
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if r.Apps[0].Readme != "README.md" {
		t.Errorf("readme: %q", r.Apps[0].Readme)
	}
	if d, err := a.Doc("Tools/foo", "README.md"); err != nil || d.Text != "# foo\n" {
		t.Errorf("%+v, %v", d, err)
	}
	if _, err := a.Doc("bar", "README.md"); err == nil {
		t.Error("登録していないものを読めた")
	}

	if ds, err := a.Docs("Tools/foo"); err != nil || strings.Join(ds, " ") != "README.md TODO.md" {
		t.Errorf("%q, %v", ds, err)
	}
	if _, err := a.Docs("bar"); err == nil {
		t.Error("登録していないものを探せた")
	}

	var shown []string
	a.opt.OpenDoc = func(app, path string) { shown = append(shown, app+" "+path) }
	if err := a.OpenDoc("Tools/foo", "README.md"); err != nil || len(shown) != 1 || shown[0] != "Tools/foo README.md" {
		t.Errorf("%q, %v", shown, err)
	}
	for _, x := range []string{"none.md", "run.bat", "../out.png"} {
		if err := a.OpenDoc("Tools/foo", x); err == nil || len(shown) != 1 {
			t.Errorf("%s: 開けてしまった(%q)", x, shown)
		}
	}

	a.opt.OpenNews = func(app string) { shown = append(shown, app) }
	if err := a.OpenNews("Tools/foo"); err != nil || len(shown) != 2 || shown[1] != "Tools/foo" {
		t.Errorf("%q, %v", shown, err)
	}
	if err := a.OpenNews("bar"); err == nil || len(shown) != 2 {
		t.Errorf("登録していないものを開けてしまった(%q)", shown)
	}

	for path, want := range map[string]string{"docs/a b.svg": "image/svg+xml", "README.md": "", "../out.png": "", "none.png": ""} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/?"+url.Values{"app": {"Tools/foo"}, "path": {path}}.Encode(), nil))
		if ok := w.Code == 200; ok != (want != "") || ok && (w.Header().Get("Content-Type") != want || w.Body.String() != "<svg/>") {
			t.Errorf("%s: %d %v %q", path, w.Code, w.Header(), w.Body)
		}
	}

	// ファイルは、プログラムとして動かさずに VS Code で開く
	if err := a.OpenFile("Tools/foo", "run.bat"); err != nil || !strings.HasPrefix(opened, "vscode://file/") || !strings.HasSuffix(opened, "/foo/run.bat") {
		t.Errorf("%q, %v", opened, err)
	}
	if err := a.OpenFile("Tools/foo", "docs"); err != nil || opened != filepath.Join(dir, "docs")+string(filepath.Separator) {
		t.Errorf("%q, %v", opened, err)
	}
	for _, x := range []string{"https://example.com/a?b=c#d", "http://example.com", "mailto:a@example.com"} {
		if err := a.OpenURL(x); err != nil || opened != x {
			t.Errorf("%q, %v", opened, err)
		}
	}
	opened = ""
	for _, x := range []string{"../out.png", "none"} {
		if err := a.OpenFile("Tools/foo", x); err == nil || opened != "" {
			t.Errorf("%s: 開けてしまった(%q)", x, opened)
		}
	}
	for _, x := range []string{"", "file:///C:/Windows/notepad.exe", "vscode://file/x", "javascript:alert(1)", `C:\x.exe`, `\\host\x.exe`, "x.exe", "https:x"} {
		if err := a.OpenURL(x); err == nil || opened != "" {
			t.Errorf("%s: 開けてしまった(%q)", x, opened)
		}
	}
}
