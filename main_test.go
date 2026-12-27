package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/secondarykey/habu/status"
)

func TestRunStatus(t *testing.T) {
	root := t.TempDir()
	put := func(p, body string) {
		p = filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("Apps/one/TODO.md", "| | 課題 |\n|---|---|\n| 🔧 | A <-> B |\n")
	put("Apps/two/a.txt", "a")
	if _, err := status.AddProjects(root, []status.Project{
		{Cat: "Apps", Name: "one", Dir: filepath.Join(root, "Apps", "one")},
		{Cat: "Apps", Name: "two", Dir: filepath.Join(root, "Apps", "two")},
	}); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := runStatus(append(args, "-data", root), &out, &errOut)
		return code, out.String()
	}
	code, out := run("ONE", "--json")
	var r status.Report
	if err := json.Unmarshal([]byte(out), &r); code != 0 || err != nil {
		t.Fatalf("%d %v\n%s", code, err, out)
	}
	if len(r.Apps) != 1 || r.Apps[0].Name != "Apps/one" || r.Apps[0].Group != status.Doing || r.Apps[0].Todos[0].Items[0].Text != "A <-> B" {
		t.Errorf("%s", out)
	}
	if code, out := run("--json", "無い"); code != 1 || out != "" {
		t.Errorf("無いアプリ: %d %q", code, out)
	}
	if code, _ := run(); code != 0 {
		t.Errorf("画面に出す: %d", code)
	}
}
