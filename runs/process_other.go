//go:build !windows

package runs

import (
	"errors"
	"os"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// start は、Windows のほかではまだ動かせない。
func start(line, dir, exit string, out *os.File) (process, error) {
	return process{}, errors.New(lang.T("ここではコマンドを動かせません", "Commands can't be run here"))
}

func (p process) alive() bool { return false }

func (p process) kill() error { return nil }

func decodeOEM(b []byte) string { return strings.ToValidUTF8(string(b), "\ufffd") }
