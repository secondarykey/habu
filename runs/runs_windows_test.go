package runs

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// HABU_TEST があれば、テストの代わりにその役をする。
func TestMain(m *testing.M) {
	switch os.Getenv("HABU_TEST") {
	case "":
		os.Exit(m.Run())
	case "habu": // コマンドを動かしたまま、強制終了される habu
		if err := Open(os.Getenv("HABU_TEST_RUNS")).Start(os.Getenv("HABU_TEST_DIR"), "install", os.Getenv("HABU_TEST_LINE")); err != nil {
			os.Exit(1)
		}
		time.Sleep(time.Minute)
	case "sleep": // 終わらないコマンドが動かしたもの
		os.WriteFile(os.Getenv("HABU_TEST_PID"), []byte(strconv.Itoa(os.Getpid())), 0o600)
		time.Sleep(time.Minute)
	}
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 200 {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("終わらない: ", what)
}

func wait(t *testing.T, r *Runs, dir string) Run {
	t.Helper()
	var x Run
	until(t, "コマンド", func() bool { x = r.History(dir, "x")[0]; return x.State != Running })
	return x
}

func workDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "a b & c")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// コマンドプロンプトに打ったとおりに動き、出力と成否が残ること
func TestStart(t *testing.T) {
	dir, r := workDir(t), Open(filepath.Join(t.TempDir(), "まだ 無い!%x%"))
	for _, c := range []struct {
		line, out string
		state     State
		code      int
	}{
		{`cd`, dir + "\n", OK, 0},
		{`echo "a & b"&& echo 日本語! ^& %OS%`, "\"a & b\"\n日本語! & Windows_NT\n", OK, 0},
		{`echo a 1>&2 & exit 3`, "a\n", Failed, 3},
		{`(exit /b 5) && echo no`, "", Failed, 5},
		{`set /p x=? & echo end`, "? end\n", OK, 0}, // 聞かれても待たない
		{`echo a) & echo "b`, "a)\n\"b\n", OK, 0},
	} {
		if err := r.Start(dir, "x", c.line); err != nil {
			t.Fatal(err)
		}
		x := wait(t, r, dir)
		out, _, _, err := r.Output(dir, x.ID)
		out = regexp.MustCompile(` +\n`).ReplaceAllString(out, "\n") // echo は & の前の空白も出す
		if err != nil || !strings.EqualFold(out, c.out) || x.State != c.state || x.Code != c.code || x.End == nil {
			t.Errorf("%s: %q, %+v, %v", c.line, out, x, err)
		}
	}
	if err := r.Start(filepath.Join(dir, "none"), "x", "cd"); err == nil {
		t.Error("無いフォルダで動かした")
	}
	if ds, _ := os.ReadDir(r.dir); len(ds) != 6 {
		t.Errorf("記録の数: %d", len(ds))
	}
}

// habu が途中で強制終了されても最後まで進み、次に開いた habu で成否と出力が分かること。気づくまでは、開き直しても知らせること
func TestKilled(t *testing.T) {
	dir, data := workDir(t), t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	habu := exec.Command(exe)
	flag := filepath.Join(dir, "killed")
	habu.Env = append(os.Environ(), "HABU_TEST=habu", "HABU_TEST_RUNS="+data, "HABU_TEST_DIR="+dir,
		"HABU_TEST_LINE=echo start& (for /l %i in (1,1,100) do @if not exist killed ping -n 2 127.0.0.1 >nul) & echo end& exit 7")
	if err := habu.Start(); err != nil {
		t.Fatal(err)
	}
	var r *Runs
	until(t, "始まり", func() bool {
		r = Open(data)
		h := r.History(dir, "install")
		if len(h) == 0 {
			return false
		}
		s, _, _, _ := r.Output(dir, h[0].ID)
		return strings.Contains(s, "start")
	})
	habu.Process.Kill()
	habu.Wait()
	r = Open(data)
	if latest := r.Latest(); len(latest) != 1 || latest[0].State != Running || latest[0].Unseen {
		t.Fatalf("habu が終わったあと: %+v", latest)
	}
	os.WriteFile(flag, nil, 0o600)
	var latest []Run
	until(t, "続き", func() bool { latest = r.Latest(); return latest[0].State != Running })
	if !latest[0].Unseen || latest[0].State != Failed || latest[0].Code != 7 {
		t.Errorf("%+v", latest)
	}
	if s, _, _, err := r.Output(dir, latest[0].ID); err != nil || s != "start\nend\n" {
		t.Errorf("%q, %v", s, err)
	}
	r = Open(data)
	if latest := r.Latest(); len(latest) != 1 || !latest[0].Unseen {
		t.Errorf("気づいていないのに、開き直すと消えた: %+v", latest)
	}
	if err := r.Seen(dir, latest[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, r := range []*Runs{r, Open(data)} {
		if latest := r.Latest(); len(latest) != 1 || latest[0].State != Failed || latest[0].Unseen {
			t.Errorf("気づいたのに、もう一度知らせた: %+v", latest)
		}
	}
}

// 終わらないコマンドを、それが動かしたものごと止められること。動いている間は、もう1つ動かさないこと
func TestStop(t *testing.T) {
	dir, r := workDir(t), Open(t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HABU_TEST", "sleep")
	t.Setenv("HABU_TEST_PID", pidFile)
	if err := r.Start(dir, "x", `cmd /c "`+exe+`" & echo no`); err != nil {
		t.Fatal(err)
	}
	var pid int
	until(t, "始まり", func() bool {
		b, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(string(b))
		return pid > 0
	})
	at, err := created(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(dir, "x", "cd"); err == nil {
		t.Error("2つ動いた")
	}
	if err := r.Stop(dir, r.History(dir, "x")[0].ID); err != nil {
		t.Fatal(err)
	}
	x := wait(t, r, dir)
	if s, _, _, _ := r.Output(dir, x.ID); x.State != Stopped || s != "" {
		t.Errorf("%+v, %q", x, s)
	}
	until(t, "中のプロセス", func() bool { return !process{pid, at}.alive() })
	if latest := r.Latest(); latest[0].Unseen {
		t.Errorf("止めたのに知らせた: %+v", latest)
	}
	if latest := Open(r.dir).Latest(); len(latest) != 1 || latest[0].State != Stopped {
		t.Errorf("開き直すと変わった: %+v", latest)
	}
}

// 多すぎるものは、古いほうから消すこと。終了コードの無いものは、途中で終わったとみなすこと
func TestClean(t *testing.T) {
	dir, r := workDir(t), Open(t.TempDir())
	for range keepRuns + 2 {
		if err := r.Start(dir, "x", "cd"); err != nil {
			t.Fatal(err)
		}
		wait(t, r, dir)
	}
	first := r.all[0].run.ID
	if ds, _ := os.ReadDir(r.dir); len(ds) != keepRuns {
		t.Errorf("記録の数: %d", len(ds))
	}
	os.Remove(filepath.Join(r.dir, first, exitFile))
	r = Open(r.dir)
	if h := r.History(dir, "x"); len(h) != keepRuns || h[len(h)-1].State != Lost {
		t.Errorf("%d, %+v", len(h), h[len(h)-1])
	}
}

func TestCleanText(t *testing.T) {
	sjis := "\x93\xfa\x96{\x8c\xea" // 日本語
	for in, want := range map[string]string{
		"日本語\r\n" + sjis + "\r\nend":            "日本語\n日本語\nend",
		"\x1b[32m✓\x1b[0m ok\x1b]0;title\x07\n": "✓ ok\n",
		"10%\r50%\r100%\r\nnext\r":              "100%\nnext",
		"":                                      "",
	} {
		if got := clean([]byte(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	file := filepath.Join(t.TempDir(), "x")
	os.WriteFile(file, []byte("first"+strings.Repeat("あ", maxOutput/3)+"\nlast\n"), 0o600)
	if s, size, cut, err := readTail(file); s != "last\n" || !cut || size < maxOutput || err != nil {
		t.Errorf("%q, %d, %v, %v", s, size, cut, err)
	}
}
