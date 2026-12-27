package log

import (
	"bytes"
	stdlog "log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 書式とレベルのとおりに出て、記録される位置が呼んだ側になること
func TestOutput(t *testing.T) {
	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: LevelInfo, AddSource: true})))
	t.Cleanup(func() { SetLogger(nil) })
	Info("調べました", "n", 3)
	Warnf("%d 件", 2)
	Debugf("出ない")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "msg=調べました n=3") || !strings.Contains(lines[1], `msg="2 件"`) {
		t.Fatalf("%q", lines)
	}
	for _, l := range lines {
		if !strings.Contains(l, "log_test.go:") {
			t.Errorf("位置が呼んだ側ではない: %s", l)
		}
	}
}

func keepDefault(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(old)
		slog.SetLogLoggerLevel(slog.LevelInfo)
	})
}

func TestInit(t *testing.T) {
	keepDefault(t)
	dir := filepath.Join(t.TempDir(), "logs")
	c, err := Init(Options{Dir: dir, Prefix: "habu", KeepDays: 10, Root: LevelNotice})
	if err != nil {
		t.Fatal(err)
	}
	Notice("残す")
	Info("出ない")
	slog.Error("slog を直接使うもの(Wails)")
	stdlog.Print("標準の log を使うもの(WebView2)")
	c.Close()
	b, err := os.ReadFile(filepath.Join(dir, "habu_"+time.Now().Format("20060102")+".log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[NOTICE] 残す", "[ERROR ] slog を直接", "標準の log を使うもの"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q が無い:\n%s", want, b)
		}
	}
	if strings.Contains(string(b), "出ない") {
		t.Errorf("Root より下が出た:\n%s", b)
	}
}

// フォルダを作れなくても止まらず、理由を返すこと
func TestInitWithoutDir(t *testing.T) {
	keepDefault(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Init(Options{Dir: filepath.Join(file, "logs"), Prefix: "habu"})
	if err == nil || c == nil {
		t.Fatalf("%v %v", c, err)
	}
	c.Close()
}

// テストの実行ファイルを起動し直して、本当に panic させる
func TestCatchCrash(t *testing.T) {
	if dir := os.Getenv("HABU_CRASH_DIR"); dir != "" {
		if err := CatchCrash(dir, "habu"); err != nil {
			t.Fatal(err)
		}
		go panic("boom")
		time.Sleep(10 * time.Second)
		return
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCatchCrash$")
	cmd.Env = append(os.Environ(), "HABU_CRASH_DIR="+dir)
	if cmd.Run() == nil {
		t.Fatal("異常終了するはず")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "habu_crash.log")); !strings.Contains(string(b), "panic: boom") {
		t.Errorf("%q", b)
	}
}
