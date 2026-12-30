package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const echoTo = "HABU_TEST_ECHO" // これがあれば、渡された引数と今のフォルダをそのファイルに書いて終わる

func TestMain(m *testing.M) {
	if file := os.Getenv(echoTo); file != "" {
		dir, _ := os.Getwd()
		b, _ := json.Marshal(append([]string{dir}, os.Args[1:]...))
		os.WriteFile(file+".tmp", b, 0o600)
		os.Rename(file+".tmp", file)
		return
	}
	os.Exit(m.Run())
}

// 空白や & のあるフォルダでも、1つの引数として届き、そこで動くこと
func TestRunProgram(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "a b & c")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	batch := filepath.Join(t.TempDir(), "my editor.cmd")
	if err := os.WriteFile(batch, []byte("@\""+exe+"\" %*\r\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, program := range []string{exe, batch} {
		out := filepath.Join(t.TempDir(), "out")
		t.Setenv(echoTo, out)
		if err := runProgram(program, `-n {dir} --cd={dir} "{dir}\x"`, dir); err != nil {
			t.Fatal(err)
		}
		var b []byte
		for range 100 {
			if b, err = os.ReadFile(out); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		var got []string
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("%s: %v", program, err)
		}
		if want := []string{dir, "-n", dir, "--cd=" + dir, dir + `\x`}; !slices.EqualFunc(got, want, strings.EqualFold) {
			t.Errorf("%s: %q", program, got)
		}
	}
}

// 開くフォルダの中にある同じ名前のものは動かさないこと
func TestRunProgramNotInDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "habu-no-such.cmd"), []byte("@exit\r\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runProgram("habu-no-such", "", dir); err == nil {
		t.Error("動かしてしまった")
	}
}

// 空白や & のあるフォルダで動き、" で囲んだものも && の後ろも、コマンドプロンプトに打ったとおりに動くこと
func TestRunCommand(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "a b & c")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv(echoTo, out)
	if err := runCommand(`cd . && "`+exe+`" "x y" z & exit`, dir); err != nil {
		t.Fatal(err)
	}
	var got []string
	for range 100 {
		if b, err := os.ReadFile(out); err == nil {
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if want := []string{dir, "x y", "z"}; !slices.EqualFunc(got, want, strings.EqualFold) {
		t.Errorf("%q", got)
	}
}
