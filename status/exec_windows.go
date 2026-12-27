package status

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// gitCommand は git を動かすコマンドを作る。
// 画面のアプリはコンソールを持たないので、そのまま起動すると git のたびに黒いウィンドウが開く。それを出さない。
func gitCommand(args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}
