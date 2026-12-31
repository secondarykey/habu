// Package runs は、プロジェクトのコマンドを窓を出さずに動かし、出力と成否をファイルに残す。
//
// habu 自身を入れ替えるコマンドのように、途中で habu が終了しても、コマンドは最後まで進む。
// 出力はコマンドがファイルに直接書き、成否もコマンドの側で書くので、次に開いた habu がファイルから読める。
//
//	<dir>/20261231-055012-123/run.json   何を、いつ動かしたか
//	<dir>/20261231-055012-123/out.log    出力
//	<dir>/20261231-055012-123/exit       終了コード。終わったらできる
package runs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
)

const (
	keepRuns = 10                  // 1つのコマンドで残す数
	keepTime = 30 * 24 * time.Hour // これより前に終わったものは消す

	infoFile = "run.json"
	outFile  = "out.log"
	exitFile = "exit"
)

// State は動かしたコマンドの今。
type State string

const (
	Running State = "running"
	OK      State = "ok"      // 終了コードが 0
	Failed  State = "failed"  // 終了コードが 0 でない
	Stopped State = "stopped" // 画面から止めた
	Lost    State = "lost"    // 終了コードを残さずに終わった(PC の電源を切ったなど)
)

// Run は動かしたコマンド1回分。
type Run struct {
	ID    string     `json:"id"`
	Dir   string     `json:"dir"`     // 動かしたフォルダ
	Name  string     `json:"name"`    // ボタンの名前
	Line  string     `json:"command"` // 動かしたもの
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end"` // 動いている間と、いつ終わったか分からないときは null
	State State      `json:"state"`
	Code  int        `json:"code"` // 終了コード

	Unseen bool `json:"unseen"` // 終わったことに、まだ気づいていない。Seen で消える
}

// info は run.json に残すもの。
type info struct {
	Dir     string    `json:"dir"`
	Name    string    `json:"name"`
	Line    string    `json:"command"`
	Start   time.Time `json:"start"`
	Process process   `json:"process"`
	Stopped bool      `json:"stopped,omitempty"`
	Told    bool      `json:"told,omitempty"` // 終わったことに気づいた
}

// process は動かしたプロセス。番号は使い回されるので、始まった時刻も合わせて見分ける。
type process struct {
	PID     int   `json:"pid"`
	Created int64 `json:"created"`
}

type entry struct {
	info
	run Run
}

// Runs は、動かしたコマンドの記録。
type Runs struct {
	dir string
	mu  sync.Mutex
	all []*entry // 古いほうから
}

// Open は dir に残してある記録を読む。古いものは消す。
func Open(dir string) *Runs {
	r := &Runs{dir: dir}
	ds, err := os.ReadDir(dir) // 名前の順 = 古いほうから
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn("コマンドの記録を読めません", "err", err)
		}
		return r
	}
	for _, d := range ds {
		var i info
		b, err := os.ReadFile(filepath.Join(dir, d.Name(), infoFile))
		if err == nil {
			err = json.Unmarshal(b, &i)
		}
		if err != nil {
			continue // 動かし始める前に終わったものなど
		}
		r.all = append(r.all, &entry{info: i, run: Run{ID: d.Name(), Dir: i.Dir, Name: i.Name, Line: i.Line, Start: i.Start, State: Running}})
	}
	r.check()
	r.clean()
	return r
}

func (r *Runs) path(e *entry, file string) string { return filepath.Join(r.dir, e.run.ID, file) }

// Start は line を dir で動かす。同じコマンドが動いている間は、もう1つは動かさない。
func (r *Runs) Start(dir, name, line string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.check()
	if e := r.last(dir, name); e != nil && e.run.State == Running {
		return fmt.Errorf(lang.T("「%s」は、まだ動いています", "“%s” is still running"), name)
	}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return err
	}
	now := time.Now()
	var id string
	for {
		id = strings.Replace(now.Format("20060102-150405.000"), ".", "-", 1)
		err := os.Mkdir(filepath.Join(r.dir, id), 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		now = now.Add(time.Millisecond)
	}
	e := &entry{info: info{Dir: dir, Name: name, Line: line, Start: now}}
	e.run = Run{ID: id, Dir: dir, Name: name, Line: line, Start: now, State: Running}
	fail := func(err error) error {
		os.RemoveAll(filepath.Join(r.dir, id))
		return err
	}
	out, err := os.OpenFile(r.path(e, outFile), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fail(err)
	}
	defer out.Close() // コマンドは複製を持つ
	if e.Process, err = start(line, dir, r.path(e, exitFile), out); err != nil {
		out.Close()
		return fail(err)
	}
	r.all = append(r.all, e)
	r.clean()
	if err := r.save(e); err != nil {
		log.Warn("コマンドの記録を残せません", "name", name, "err", err) // 動いてはいる
	}
	return nil
}

func (r *Runs) save(e *entry) error {
	b, err := json.Marshal(e.info)
	if err != nil {
		return err
	}
	file := r.path(e, infoFile)
	if err := os.WriteFile(file+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// last は、dir のコマンド name を最後に動かしたもの。無ければ nil。
func (r *Runs) last(dir, name string) *entry {
	for _, e := range slices.Backward(r.all) {
		if e.run.Dir == dir && e.run.Name == name {
			return e
		}
	}
	return nil
}

// check は、動いているはずのものが終わったかを調べる。
func (r *Runs) check() {
	for _, e := range r.all {
		if e.run.State != Running {
			continue
		}
		alive := e.Process.alive() // 終了コードより先に見る。逆だと、間に終わったものを Lost にしてしまう
		code, end, ok := r.exit(e)
		switch {
		case e.Stopped && alive:
			continue
		case e.Stopped:
			e.run.State = Stopped
		case ok && code == 0:
			e.run.State = OK
		case ok:
			e.run.State = Failed
		case alive:
			continue
		default:
			e.run.State = Lost
		}
		if ok {
			e.run.Code, e.run.End = code, &end
		}
		if !e.Told {
			log.Notice("コマンドが終わりました", "name", e.Name, "dir", e.Dir, "state", e.run.State, "code", e.run.Code)
		}
	}
}

// exit は終了コードと、終わった時刻。まだ書かれていなければ ok は false。
func (r *Runs) exit(e *entry) (code int, end time.Time, ok bool) {
	file := r.path(e, exitFile)
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, end, false
	}
	if code, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
		return 0, end, false // 書いている途中
	}
	if fi, err := os.Stat(file); err == nil {
		end = fi.ModTime()
	}
	return code, end, true
}

// clean は、多すぎるものと古いものを消す。動いているものは消さない。
func (r *Runs) clean() {
	count := map[[2]string]int{}
	var keep []*entry
	for _, e := range slices.Backward(r.all) {
		key := [2]string{e.run.Dir, e.run.Name}
		count[key]++
		if e.run.State != Running && (count[key] > keepRuns || time.Since(e.run.Start) > keepTime) {
			if err := os.RemoveAll(filepath.Join(r.dir, e.run.ID)); err != nil {
				log.Warn("古いコマンドの記録を消せません", "id", e.run.ID, "err", err)
			}
			continue
		}
		keep = append(keep, e)
	}
	slices.Reverse(keep)
	r.all = keep
}

// Latest は、コマンドごとに最後に動かしたもの。
func (r *Runs) Latest() []Run {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.check()
	out := []Run{}
	for _, e := range r.all {
		if r.last(e.run.Dir, e.run.Name) == e {
			x := e.run
			x.Unseen = x.State != Running && !e.Told
			out = append(out, x)
		}
	}
	return out
}

// Seen は、dir で動かした id が終わったことに気づいたと残す。habu を開き直しても、もう知らせない。
func (r *Runs) Seen(dir, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.find(dir, id)
	if err != nil || e.Told || e.run.State == Running {
		return err
	}
	e.Told = true
	return r.save(e)
}

// History は dir のコマンド name を動かしたもの。新しいほうから。
func (r *Runs) History(dir, name string) []Run {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.check()
	out := []Run{}
	for _, e := range slices.Backward(r.all) {
		if e.run.Dir == dir && e.run.Name == name {
			out = append(out, e.run)
		}
	}
	return out
}

func (r *Runs) find(dir, id string) (*entry, error) {
	for _, e := range r.all {
		if e.run.ID == id && e.run.Dir == dir {
			return e, nil
		}
	}
	return nil, errors.New(lang.T("この記録は、もうありません", "This record no longer exists"))
}

// Stop は、dir で動かした id と、それが動かしたものを全部止める。もう終わっていれば何もしない。
func (r *Runs) Stop(dir, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.check()
	e, err := r.find(dir, id)
	if err != nil || e.run.State != Running {
		return err
	}
	if err := e.Process.kill(); err != nil && e.Process.alive() {
		return fmt.Errorf(lang.T("止められませんでした: %w", "Could not stop it: %w"), err)
	}
	e.Stopped, e.Told = true, true // 自分で止めたので、気づいている
	log.Notice("コマンドを止めました", "name", e.Name, "dir", e.Dir)
	return r.save(e)
}

// Output は、dir で動かした id の出力の終わりのほうを返す。size は出力の全体の大きさ、cut は初めのほうを省いたか。
func (r *Runs) Output(dir, id string) (text string, size int64, cut bool, err error) {
	r.mu.Lock()
	e, err := r.find(dir, id)
	r.mu.Unlock()
	if err != nil {
		return "", 0, false, err
	}
	return readTail(r.path(e, outFile))
}
