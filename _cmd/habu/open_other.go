//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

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
