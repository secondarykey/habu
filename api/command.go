package api

import (
	"errors"
	"fmt"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
	"github.com/secondarykey/habu/runs"
	"github.com/secondarykey/habu/status"
)

// RunsDir はデータのフォルダの中で、動かしたコマンドの出力を置く所。
const RunsDir = "runs"

// RunCommand は app に登録してあるコマンド c を、窓を出さずに動かす。終わるのは待たない(CommandRuns で分かる)。
// 画面に出ていたものと違うコマンドを動かさないように、登録してあるものと同じか、動かす直前に確かめる。
func (a *App) RunCommand(app string, c status.Command) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	if err := status.CheckCommand(a.opt.Data, s.Name, s.Dir, c); err != nil {
		return err
	}
	if err := a.runs.Start(s.Dir, c.Name, c.Line); err != nil {
		log.Warn("コマンドを動かせませんでした", "name", s.Name, "command", c.Name, "err", err)
		return err
	}
	log.Notice("コマンドを動かしました", "name", s.Name, "command", c.Name)
	return nil
}

// CommandRuns は、動かしたコマンドの今。
type CommandRuns struct {
	Latest []runs.Run `json:"latest"` // コマンドごとに、最後に動かしたもの
}

// CommandRuns は、動かしたコマンドが今どうなっているかを返す。
func (a *App) CommandRuns() CommandRuns { return CommandRuns{Latest: a.runs.Latest()} }

// SeenCommand は、フォルダ dir で動かした id が終わったことに気づいたと残す。登録を外したものでもよい。
func (a *App) SeenCommand(dir, id string) error { return a.runs.Seen(dir, id) }

// CommandLog は、動かしたコマンド1回分の出力。
type CommandLog struct {
	Run     runs.Run   `json:"run"`
	History []runs.Run `json:"history"` // 同じコマンドを動かしたもの。新しいほうから
	Text    string     `json:"text"`
	Cut     bool       `json:"cut"`  // 長いので、初めのほうを省いた
	Mark    string     `json:"mark"` // 出力の見分け。変わっていなければ同じ
	Same    bool       `json:"same"` // Mark が渡されたものと同じ。Text は入らない
}

// CommandLog は、app のコマンド name の出力を返す。id が空なら、最後に動かしたもの。have は前に受け取った Mark。
func (a *App) CommandLog(app, name, id, have string) (*CommandLog, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	out := &CommandLog{History: a.runs.History(s.Dir, name)}
	for _, r := range out.History {
		if id == "" || r.ID == id {
			out.Run = r
			break
		}
	}
	if out.Run.ID == "" {
		return nil, errors.New(lang.T("この記録は、もうありません", "This record no longer exists"))
	}
	text, size, cut, err := a.runs.Output(s.Dir, out.Run.ID)
	if err != nil {
		return nil, err
	}
	out.Cut, out.Mark = cut, fmt.Sprintf("%s %d", out.Run.ID, size)
	if out.Same = out.Mark == have; !out.Same {
		out.Text = text
	}
	return out, nil
}

// StopCommand は、app で動かした id を止める。
func (a *App) StopCommand(app, id string) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	return a.runs.Stop(s.Dir, id)
}

// OpenLog は、app のコマンド name の出力を、別のウィンドウで開く。
func (a *App) OpenLog(app, name string) error {
	if _, err := a.find(app); err != nil {
		return err
	}
	a.opt.OpenLog(app, name)
	return nil
}
