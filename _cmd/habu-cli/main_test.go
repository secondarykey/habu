package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// 決まりに載せた TODO.md の形が、画面から作るものと同じこと
func TestRulesTodo(t *testing.T) {
	want := ""
	for _, l := range strings.SplitAfter(status.NewTodo(), "\n") {
		if strings.TrimSpace(l) != "" {
			l = "  " + l
		}
		want += l
	}
	if !strings.Contains(strings.ReplaceAll(rules, "\r\n", "\n"), "```markdown\n"+want) {
		t.Errorf("rules.md に無い:\n%s", want)
	}
}

func TestRun(t *testing.T) {
	for _, x := range []struct {
		args []string
		code int
		out  string // 標準出力に出すもの。空なら何も出さない
	}{
		{nil, 2, ""},
		{[]string{"stauts"}, 2, ""},
		{[]string{"help"}, 0, usage},
		{[]string{"rules"}, 0, rules},
		{[]string{"version"}, 0, displayVersion() + "\n"},
	} {
		var out, errOut bytes.Buffer
		if code := run(x.args, &out, &errOut); code != x.code || out.String() != x.out {
			t.Errorf("%v: %d %q", x.args, code, out.String())
		}
	}
}
