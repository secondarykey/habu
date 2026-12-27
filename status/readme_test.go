package status

import (
	"path/filepath"
	"testing"
)

// 先頭に BOM のある README でも、見出しではなく本文の行を概要にする。
func TestReadmeSummaryBOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "\ufeff# reader\n\n画像を読むライブラリ。\n")
	// 名前は game/reader のように見出しと違うことがある
	if got, want := readmeSummary(path, "game/reader"), "画像を読むライブラリ。"; got != want {
		t.Errorf("readmeSummary = %q, want %q", got, want)
	}
}
