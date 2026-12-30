//go:build !windows

package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/secondarykey/habu/api"
	"github.com/secondarykey/habu/lang"
)

// systemDark は、Windows のほかではまだ調べない。
func systemDark() bool { return true }

// systemLanguage は OS の言語(ja か en)。
func systemLanguage() string {
	if strings.HasPrefix(cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG")), "ja") {
		return lang.Japanese
	}
	return lang.English
}

// openExternal は URL かフォルダを、OS で関連付けられたもので開く。
func openExternal(target string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, target).Run()
}

// runProgram は program を dir で動かす。引数は空白で区切るだけで、" で囲んだものには、まだ対応していない。
func runProgram(program, args, dir string) error {
	xs := strings.Fields(args)
	for i := range xs {
		xs[i] = strings.ReplaceAll(xs[i], api.DirMark, dir)
	}
	cmd := exec.Command(program, xs...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return fmt.Errorf(lang.T("開けませんでした: %w", "Could not open: %w"), err)
	}
	go cmd.Wait()
	return nil
}

// runCommand は、Windows のほかではまだ動かせない。
func runCommand(line, dir string) error {
	return errors.New(lang.T("ここではコマンドを動かせません", "Commands can't be run here"))
}

// terminal は、Windows のほかではまだ開けない。
func terminal() (name, icon string, open func(dir string) error) { return "", "", nil }

// openerIcon は、Windows のほかではまだ取り出せない。画面が、頭文字などで代える。
func openerIcon(id, program, terminal string) ([]byte, error) { return nil, nil }
