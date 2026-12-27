//go:build !windows

package status

import "os/exec"

// gitCommand は git を動かすコマンドを作る(Windows ではコンソールを出さないようにする。exec_windows.go)。
func gitCommand(args ...string) *exec.Cmd { return exec.Command("git", args...) }
