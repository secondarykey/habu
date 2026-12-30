package runs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	createNoWindow          = 0x08000000
	processQueryLimitedInfo = 0x1000
	synchronize             = 0x00100000
	waitTimeout             = 0x102
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	getSystemDirectory  = kernel32.NewProc("GetSystemDirectoryW")
	getOEMCP            = kernel32.NewProc("GetOEMCP")
	multiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
)

// system は Windows のフォルダにあるもの。PATH や動かすフォルダにある、同じ名前のものを動かさない。
func system(name string) string {
	var buf [syscall.MAX_PATH + 1]uint16
	getSystemDirectory.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return filepath.Join(syscall.UTF16ToString(buf[:]), name)
}

// start は line を dir のコマンドプロンプトで、窓を出さずに動かす。出力は out に、終わったら終了コードを exit に書く。
//
// 終了コードは外側の cmd が書く。habu が途中で終了しても残すため。line と exit は環境変数で渡し、
// 外側の cmd では文字として展開する(/v:on)。じかに書くと、line の中の " や & を外側の cmd が読んでしまう。
func start(line, dir, exit string, out *os.File) (process, error) {
	if fi, err := os.Stat(dir); err != nil {
		return process{}, err
	} else if !fi.IsDir() {
		return process{}, fmt.Errorf("%s: %w", dir, syscall.ENOTDIR)
	}
	cmd := exec.Command(system("cmd.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd /d /v:on /s /c "cmd /s /c "!HABU_COMMAND!" & (echo !errorlevel!)>"!HABU_EXIT!""`,
		CreationFlags: createNoWindow,
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HABU_COMMAND="+line, "HABU_EXIT="+exit)
	cmd.Stdout, cmd.Stderr = out, out // ファイルなので、habu を通さずに書かれる
	if err := cmd.Start(); err != nil {
		return process{}, err
	}
	p := process{PID: cmd.Process.Pid}
	p.Created, _ = created(p.PID) // cmd を Wait するまで、番号は使い回されない
	go cmd.Wait()
	return p, nil
}

func open(pid int) (syscall.Handle, error) {
	return syscall.OpenProcess(processQueryLimitedInfo|synchronize, false, uint32(pid))
}

func created(pid int) (int64, error) {
	h, err := open(pid)
	if err != nil {
		return 0, err
	}
	defer syscall.CloseHandle(h)
	var c, e, k, u syscall.Filetime
	err = syscall.GetProcessTimes(h, &c, &e, &k, &u)
	return c.Nanoseconds(), err
}

func (p process) alive() bool {
	if t, err := created(p.PID); err != nil || t != p.Created {
		return false
	}
	h, err := open(p.PID)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	s, err := syscall.WaitForSingleObject(h, 0)
	return err == nil && s == waitTimeout
}

// kill は p と、p が動かしたものを全部止める。
func (p process) kill() error {
	if !p.alive() {
		return nil
	}
	cmd := exec.Command(system("taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(p.PID))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if b, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(clean(b)))
	}
	return nil
}

// decodeOEM は、Windows のコマンドが使う文字コード(日本語なら Shift_JIS)から直す。
func decodeOEM(b []byte) string {
	cp, _, _ := getOEMCP.Call()
	out := make([]uint16, len(b)) // 文字の数がバイトの数を超えることはない
	n, _, _ := multiByteToWideChar.Call(cp, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	if n == 0 {
		return strings.ToValidUTF8(string(b), "\ufffd")
	}
	return syscall.UTF16ToString(out[:n])
}
