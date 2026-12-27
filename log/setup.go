package log

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"

	wlog "github.com/wenteasy/log"
)

// Options は Init の設定。
type Options struct {
	Dir      string     // ログファイルを置くフォルダ。無ければ作る。空ならファイルに書かない
	Prefix   string     // ログファイルの名前の頭(<Prefix>_20261227.log)
	KeepDays int        // 残す日数(今日を含む)。0 なら消さない
	Root     slog.Level // これより下は出さない
	Console  bool       // 標準エラー出力にも出す。wails3 build の exe には行き先が無いので、開発中だけ
}

// Init はログの出口を組み、slog.Default() をそこへ向ける。アプリの main の最初に1回だけ呼ぶ。
// ファイルに書けなくてもアプリは動かすので、出せる出口だけで組み、理由をエラーで返す。返す io.Closer は nil にならない。
func Init(opts Options) (io.Closer, error) {
	var sinks []slog.Handler
	var closer io.Closer = nopCloser{}
	var err error
	if opts.Dir != "" {
		var w *wlog.RollingFileWriter
		if w, err = wlog.NewRollingFileWriter(opts.Dir, wlog.Day); err == nil {
			w.SetPrefix(opts.Prefix)
			w.SetKeep(opts.KeepDays)
			w.SetErrorHandler(func(err error) { Warn("古いログを片付けられませんでした", "err", err) })
			sinks = append(sinks, wlog.NewSimpleHandler(w, opts.Root))
			closer = w
		} else {
			err = fmt.Errorf("ログのフォルダ %s を作れないので、ログはファイルに残りません: %w", opts.Dir, err)
		}
	}
	if opts.Console || len(sinks) == 0 {
		sinks = append(sinks, wlog.NewSimpleHandler(os.Stderr, opts.Root))
	}
	slog.SetDefault(slog.New(slog.NewMultiHandler(sinks...)))
	// 標準の log で書かれたもの(Wails の中の [WebView2] … など)も slog に流れる。
	// レベルを持たず Info として扱われるので、Root が高くても捨てないようにする
	slog.SetLogLoggerLevel(opts.Root)
	return closer, err
}

// CatchCrash は、異常終了(panic など)の内容を dir の <prefix>_crash.log にも書き足させる。
// wails3 build の exe では標準エラー出力に行き先が無く、何も残らずに消えるため。
func CatchCrash(dir, prefix string) error {
	f, err := os.OpenFile(filepath.Join(dir, prefix+"_crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close() // SetCrashOutput は複製を持つので、閉じてよい
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
