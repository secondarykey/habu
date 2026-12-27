// Package log は habu のログ。habu のコードはここの関数でログを出す(標準の log・slog・wenteasy/log を直接使わない)。
//
//	log.Info("登録しました", "name", name) // slog と同じ「メッセージ + キーと値」
//	log.Infof("%d 件を調べました", n)      // printf の形
//
// 土台は github.com/wenteasy/log。画面(_cmd/habu)は main の最初に Init を呼び、slog.Default() をここの出口に向ける。
// status などをライブラリとして使う人は、Init を呼ばなくてよい(slog.Default() に出る)。habu のログだけ別にするなら SetLogger。
package log

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync/atomic"
	"time"

	wlog "github.com/wenteasy/log"
)

// 型は slog.Level なので、使う側は wenteasy/log を知らなくてよい。
const (
	LevelTrace  = wlog.LevelTrace
	LevelDebug  = wlog.LevelDebug
	LevelInfo   = wlog.LevelInfo
	LevelNotice = wlog.LevelNotice
	LevelWarn   = wlog.LevelWarn
	LevelError  = wlog.LevelError
)

var logger atomic.Pointer[slog.Logger]

// SetLogger は habu のログの出し先を決める。nil で slog.Default() に戻る。
func SetLogger(l *slog.Logger) { logger.Store(l) }

// Logger は今の出し先(SetLogger で決めていなければ slog.Default())。*slog.Logger を受け取るもの(Wails など)に渡す。
func Logger() *slog.Logger {
	if l := logger.Load(); l != nil {
		return l
	}
	return slog.Default()
}

func Trace(msg string, args ...any)  { output(LevelTrace, msg, "", nil, args) }
func Debug(msg string, args ...any)  { output(LevelDebug, msg, "", nil, args) }
func Info(msg string, args ...any)   { output(LevelInfo, msg, "", nil, args) }
func Notice(msg string, args ...any) { output(LevelNotice, msg, "", nil, args) }
func Warn(msg string, args ...any)   { output(LevelWarn, msg, "", nil, args) }
func Error(msg string, args ...any)  { output(LevelError, msg, "", nil, args) }

func Tracef(format string, args ...any)  { output(LevelTrace, "", format, args, nil) }
func Debugf(format string, args ...any)  { output(LevelDebug, "", format, args, nil) }
func Infof(format string, args ...any)   { output(LevelInfo, "", format, args, nil) }
func Noticef(format string, args ...any) { output(LevelNotice, "", format, args, nil) }
func Warnf(format string, args ...any)   { output(LevelWarn, "", format, args, nil) }
func Errorf(format string, args ...any)  { output(LevelError, "", format, args, nil) }

// runtime.Callers → output → 公開関数 → 呼び出し元。
// output は公開関数から直接呼ぶ。間に関数を挟むと、記録される位置が呼んだ側ではなくなる(wenteasy/log の Info などを包まないのも同じ理由)。
const callerSkip = 3

func output(level slog.Level, msg, format string, fargs, attrs []any) {
	l := Logger()
	ctx := context.Background()
	if !l.Enabled(ctx, level) {
		return
	}
	if format != "" {
		msg = fmt.Sprintf(format, fargs...)
	}
	var pcs [1]uintptr
	runtime.Callers(callerSkip, pcs[:])
	r := slog.NewRecord(time.Now(), level, msg, pcs[0])
	r.Add(attrs...)
	_ = l.Handler().Handle(ctx, r)
}
