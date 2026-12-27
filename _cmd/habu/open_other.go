//go:build !windows

package main

import (
	"cmp"
	"os"
	"os/exec"
	"runtime"
	"strings"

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

// terminal は、Windows のほかではまだ開けない。
func terminal() (name string, open func(dir string) error) { return "", nil }
