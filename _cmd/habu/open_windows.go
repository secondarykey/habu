package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// openExternal は URL かフォルダを、Windows で関連付けられたもので開く。
func openExternal(target string) error { return shellOpen(target, "") }

// shellOpen は target を開く。プログラムなら dir で動かす(空なら今のフォルダ)。
//
// フォルダも claude:// も同じやり方で開け、関連付けが無いときに画面で知らせられるよう、ShellExecute を直接呼ぶ。
func shellOpen(target, dir string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// 開く相手によっては COM が要る。すでに用意されていてもエラー(S_FALSE)が返るが、そのまま使える
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || err == windows.Errno(1) {
		defer windows.CoUninitialize()
	}
	p, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var cwd *uint16
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	verb, _ := windows.UTF16PtrFromString("open")
	err = windows.ShellExecute(0, verb, p, nil, cwd, windows.SW_SHOWNORMAL)
	switch err {
	case nil:
		return nil
	case windows.ERROR_NO_ASSOCIATION, windows.Errno(31): // 31: SE_ERR_NOASSOC
		return fmt.Errorf("開くためのアプリが入っていません: %s", target)
	}
	return fmt.Errorf("開けませんでした: %s: %w", target, err)
}

// terminal はアプリのフォルダで開くターミナルの、名前と開き方。
// Git Bash(Git for Windows に入っている)があればそれ、無ければ Windows のターミナル、それも無ければコマンドプロンプト。
func terminal() (name string, open func(dir string) error) {
	if bash := gitBash(); bash != "" {
		return "Git Bash", func(dir string) error { return start(exec.Command(bash, "--cd="+dir), dir) }
	}
	return "ターミナル", func(dir string) error {
		if wt, err := exec.LookPath("wt.exe"); err == nil {
			return start(exec.Command(wt, "-d", "."), dir) // パスの ; を区切りと読まれないように、今のフォルダで渡す
		}
		return shellOpen("cmd.exe", dir) // exec で動かすと、標準入力が空なのですぐ閉じる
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
		return fmt.Errorf("開けませんでした: %w", err)
	}
	go cmd.Wait()
	return nil
}
