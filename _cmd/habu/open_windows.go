package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/secondarykey/habu/api"
	"github.com/secondarykey/habu/lang"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// systemDark は Windows のアプリの色がダークか。app.Env.IsDarkMode は、動き出す前は答えられない。
func systemDark() bool { return w32.IsCurrentlyDarkMode() }

// systemLanguage は Windows の表示言語(ja か en)。
func systemLanguage() string {
	ls, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err == nil && len(ls) > 0 && !strings.HasPrefix(ls[0], "ja") {
		return lang.English
	}
	return lang.Japanese
}

// openExternal は URL かフォルダを、Windows で関連付けられたもので開く。
func openExternal(target string) error { return shellOpen(target, "", "") }

// runProgram は program を dir で動かす。
func runProgram(program, args, dir string) error {
	// 名前だけを ShellExecute に渡すと、dir の中の同じ名前のものが動くことがあるので、先に場所を決める
	file, err := exec.LookPath(program)
	if err != nil {
		return fmt.Errorf(lang.T("プログラムが見つかりません: %s", "Program not found: %s"), program)
	}
	return shellOpen(file, api.FillArgs(args, dir), dir)
}

// runCommand は line を、新しいコマンドプロンプトの窓を開いて dir で動かす。結果を読めるように、終わっても窓は閉じない。
//
// 窓は habu とは別に動くので、habu を終了させるコマンド(habu 自身の入れ替えなど)でも最後まで進む。
func runCommand(line, dir string) error {
	system, err := windows.GetSystemDirectory() // PATH や dir にある同じ名前のものを動かさない
	if err != nil {
		return err
	}
	// /s を付けると、外側の " だけが外れ、line の中の " はそのまま残る
	return shellOpen(filepath.Join(system, "cmd.exe"), `/s /k "`+line+`"`, dir)
}

// shellOpen は target を開く。プログラムなら args を渡して dir で動かす(空なら今のフォルダ)。
//
// フォルダも claude:// も同じやり方で開け、関連付けが無いときに画面で知らせられるよう、ShellExecute を直接呼ぶ。
func shellOpen(target, args, dir string) error {
	defer useCOM()() // 開く相手によっては要る
	p, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var params, cwd *uint16
	if args != "" {
		if params, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	verb, _ := windows.UTF16PtrFromString("open")
	err = windows.ShellExecute(0, verb, p, params, cwd, windows.SW_SHOWNORMAL)
	switch err {
	case nil:
		return nil
	case windows.ERROR_NO_ASSOCIATION, windows.Errno(31): // 31: SE_ERR_NOASSOC
		return fmt.Errorf(lang.T("開くためのアプリが入っていません: %s", "No app is installed to open %s"), target)
	}
	return fmt.Errorf(lang.T("開けませんでした: %s: %w", "Could not open %s: %w"), target, err)
}

// useCOM は今のスレッドで COM を使えるようにし、片付ける関数を返す。
func useCOM() (done func()) {
	runtime.LockOSThread()
	// すでに用意されていてもエラー(S_FALSE)が返るが、そのまま使える
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err != nil && err != windows.Errno(1) {
		return runtime.UnlockOSThread
	}
	return func() {
		windows.CoUninitialize()
		runtime.UnlockOSThread()
	}
}

// terminal はアプリのフォルダで開くターミナルの、名前(決まった名前が無ければ空)と、アイコンを取り出すもの(shellIcon に渡す)と、開き方。
// Git Bash(Git for Windows に入っている)があればそれ、無ければ Windows のターミナル、それも無ければコマンドプロンプト。
func terminal() (name, icon string, open func(dir string) error) {
	if bash := gitBash(); bash != "" {
		return "Git Bash", bash, func(dir string) error { return start(exec.Command(bash, "--cd="+dir), dir) }
	}
	icon = "cmd.exe"
	if _, err := exec.LookPath("wt.exe"); err == nil {
		icon = `shell:AppsFolder\Microsoft.WindowsTerminal_8wekyb3d8bbwe!App`
	} else if cmd, err := exec.LookPath(icon); err == nil {
		icon = cmd
	}
	return "", icon, func(dir string) error {
		if wt, err := exec.LookPath("wt.exe"); err == nil {
			return start(exec.Command(wt, "-d", "."), dir) // パスの ; を区切りと読まれないように、今のフォルダで渡す
		}
		return shellOpen("cmd.exe", "", dir) // exec で動かすと、標準入力が空なのですぐ閉じる
	}
}

// gitBash は git-bash.exe の場所。無ければ空。
// PATH の git は scoop などの中継ぎのことがあるので、git 自身に聞いた場所(<Git>/mingw64/libexec/git-core)から辿る。
func gitBash() string {
	cmd := exec.Command("git", "--exec-path")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	bash := filepath.Join(filepath.FromSlash(strings.TrimSpace(string(b))), "..", "..", "..", "git-bash.exe")
	if _, err := os.Stat(bash); err != nil {
		return ""
	}
	return bash
}

// start は cmd を dir で動かし、終わるのを待たない。
func start(cmd *exec.Cmd, dir string) error {
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return fmt.Errorf(lang.T("開けませんでした: %w", "Could not open: %w"), err)
	}
	go cmd.Wait()
	return nil
}
