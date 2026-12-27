package main

import (
	"io"
	"path/filepath"

	"github.com/secondarykey/habu/log"
	"github.com/secondarykey/habu/status"
)

const logKeepDays = 10

// startLog はログの出口を組む。データのフォルダの logs に、日ごとのファイルで残す。
//
//   - wails3 dev: habu-dev_<日付>.log とターミナルに、Info 以上
//   - wails3 build の exe: habu_<日付>.log に、Notice 以上
//
// ログが書けなくてもアプリは止めない。書けない理由は notice で返し、画面で知らせる。
func startLog(data string) (c io.Closer, notice string) {
	opts := log.Options{Prefix: "habu", KeepDays: logKeepDays, Root: log.LevelNotice}
	if isDev {
		opts.Prefix, opts.Root, opts.Console = "habu-dev", log.LevelInfo, true
	}
	var err error
	if data == "" {
		data, err = status.DefaultData()
	}
	if err == nil {
		opts.Dir = filepath.Join(data, "logs")
	}
	c, initErr := log.Init(opts)
	if err == nil {
		err = initErr
	}
	if err == nil {
		err = log.CatchCrash(opts.Dir, opts.Prefix)
	}
	if err != nil {
		log.Warn("ログを残す準備ができません", "err", err)
		return c, "ログを残す準備ができません: " + err.Error()
	}
	return c, ""
}
