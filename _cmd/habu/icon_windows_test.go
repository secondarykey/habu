package main

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/secondarykey/habu/api"
)

// 取り出したアイコンが、透けた所と塗った所のある PNG になること。HABU_TEST_ICONS にフォルダを渡すと、目で見られるように書き出す
func TestOpenerIcon(t *testing.T) {
	_, terminalIcon, _ := terminal()
	for _, x := range []struct {
		id, program string
		need        bool // どの PC にもある
	}{
		{api.OpenClaude, "", false}, {api.OpenCode, "", false}, {api.OpenFolder, "", true}, {api.OpenTerminal, "", true}, {"1", "notepad.exe", true},
	} {
		b, err := openerIcon(x.id, x.program, terminalIcon)
		if err != nil {
			if x.need {
				t.Errorf("%s: %v", x.id, err)
			} else {
				t.Logf("%s: %v", x.id, err)
			}
			continue
		}
		m, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Errorf("%s: %v", x.id, err)
			continue
		}
		filled, total := 0, m.Bounds().Dx()*m.Bounds().Dy()
		for y := range m.Bounds().Dy() {
			for x := range m.Bounds().Dx() {
				if _, _, _, a := m.At(x, y).RGBA(); a > 0x8000 {
					filled++
				}
			}
		}
		t.Logf("%s: %v、塗った所 %d%%", x.id, m.Bounds().Size(), filled*100/total)
		if filled == 0 {
			t.Errorf("%s: 何も描かれていない", x.id)
		}
		if dir := os.Getenv("HABU_TEST_ICONS"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, x.id+".png"), b, 0o644); err != nil {
				t.Error(err)
			}
		}
	}

	batch := filepath.Join(t.TempDir(), "x.cmd")
	if err := os.WriteFile(batch, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := openerIcon("1", batch, ""); !errors.Is(err, errNoIcon) {
		t.Errorf(".cmd: %v", err)
	}
}
