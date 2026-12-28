package status

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadDoc(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "app")
	write(t, filepath.Join(base, "secret.md"), "外")
	write(t, filepath.Join(base, "secret.png"), "外")
	write(t, filepath.Join(dir, "Readme.md"), "\ufeff# app\n")
	write(t, filepath.Join(dir, "docs", "使い方.md"), "本文")
	write(t, filepath.Join(dir, "docs", "a.PNG"), "png")
	write(t, filepath.Join(dir, "main.go"), "package main")
	write(t, filepath.Join(dir, "sjis.md"), "\x93\xfa\x96{")
	write(t, filepath.Join(dir, "big.md"), string(make([]byte, docLimit+1)))
	write(t, filepath.Join(dir, "folder.md", "x"), "")

	if got := readmeOf(dir); got != "Readme.md" {
		t.Errorf("readmeOf = %q", got)
	}
	if got := readmeOf(base); got != "" {
		t.Errorf("README が無いのに %q", got)
	}
	for name, want := range map[string]string{"Readme.md": "# app\n", "docs/使い方.md": "本文"} {
		if d, err := ReadDoc(dir, name); err != nil || d.Text != want || d.Path != name {
			t.Errorf("%s: %+v, %v", name, d, err)
		}
	}
	bad := []string{"", "none.md", "main.go", "sjis.md", "big.md", "folder.md", "../secret.md", "docs/../../secret.md", filepath.Join(base, "secret.md")}
	if os.Symlink(filepath.Join(base, "secret.md"), filepath.Join(dir, "link.md")) == nil { // Windows では作れないことがある
		bad = append(bad, "link.md")
	}
	for _, name := range bad {
		if d, err := ReadDoc(dir, name); err == nil {
			t.Errorf("%q を読めてしまった: %.20q", name, d.Text)
		}
	}

	m, err := OpenImage(dir, "docs/a.PNG")
	if err != nil || m.Type != "image/png" {
		t.Fatalf("%+v, %v", m, err)
	}
	m.Close()
	for _, name := range []string{"Readme.md", "none.png", "../secret.png"} {
		if m, err := OpenImage(dir, name); err == nil {
			m.Close()
			t.Errorf("%q を開けてしまった", name)
		}
	}
}
