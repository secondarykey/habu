// Package api は habu の画面(_cmd/habu)が呼ぶ処理。Wails には依存しない。
//
// 状態を調べるのは status パッケージで、`habu-cli status --json` と同じ結果をそのまま画面に渡す。
package api

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
	"github.com/secondarykey/habu/runs"
	"github.com/secondarykey/habu/status"
)

// Options は App の動かし方。空の項目は既定のものになる。
type Options struct {
	Data         string                                   // データ(projects.json・INBOX.md)のフォルダ(既定: status.DefaultData)
	Version      string                                   // 画面に出す版
	Open         func(string) error                       // URL かフォルダを、OS で関連付けられたもので開く
	Terminal     func(dir string) error                   // フォルダでターミナルを開く。無ければ画面にボタンを出さない
	Run          func(program, args, dir string) error    // 足したプログラムを dir で動かす。args の DirMark は dir にする
	TerminalName string                                   // ターミナルの名前(Git Bash など)。空なら「ターミナル」
	Icon         func(id, program string) ([]byte, error) // 「開く」ボタンのアイコン(PNG)。id と program は Opener のもの
	LogErr       error                                    // ログを残す準備ができなかった理由。画面で知らせる
	Language     string                                   // OS の言語(ja / en)。設定が「システム既定」のときに使う。空なら ja
	OnSettings   func(Settings)                           // 設定が変わったときに呼ぶ
	OpenDoc      func(app, path string)                   // Markdown を、別のウィンドウで開く
	OpenNews     func(app string)                         // タグから今までの変更点を、別のウィンドウで開く
	OpenLog      func(app, command string)                // コマンドの出力を、別のウィンドウで開く
	Cache        string                                   // 前に調べた結果を置くフォルダ(既定: OS のキャッシュフォルダの habu)
}

// App は画面から呼ばれる。
type App struct {
	opt Options

	mu       sync.Mutex
	report   *status.Report
	edits    int // 登録か INBOX.md か TODO.md を書き換えた回数
	settings Settings

	scan sync.Mutex // 同時に2つ調べない
	edit sync.Mutex // 登録や設定を同時に2つ書き換えない

	details sync.Map // フォルダごとの *sync.Mutex。同じアプリを同時に2つ調べない
	fetches sync.Map // フォルダごとの *sync.Mutex。同じアプリを同時に2つ取得しない(取得した記録の FETCH_HEAD を、互いに消してしまう)

	icon  sync.Mutex        // アイコンを同時に2つ取り出さない(Windows がエクスプローラーに全アイコンの読み直しを知らせ、デスクトップが点滅する)
	icons map[string]string // 取り出したアイコン。Opener の ID と Program から、画像のデータ URL。icon で守る

	runs *runs.Runs // 動かしたコマンド

	undo   *todoUndo // 最後の TODO.md の書き換え。mu で守る
	undoID int
}

type todoUndo struct {
	id     int
	app    string
	change *status.TodoChange
}

// State は画面を開いたときに要るもの。
type State struct {
	Version  string         `json:"version"`
	Terminal string         `json:"terminal"` // ターミナルを開くボタンの名前。開けなければ空
	Notice   string         `json:"notice"`   // 知らせること。無ければ空
	Settings Settings       `json:"settings"`
	Language string         `json:"language"` // 画面に出す言語(ja / en)。設定が「システム既定」なら OS の言語
	Report   *status.Report `json:"report"`   // 前に調べた結果。無ければ null
}

// cached は前に調べた結果。Data が違えば使わない。
type cached struct {
	Data   string         `json:"data"`
	Report *status.Report `json:"report"`
}

// New は App を作る。前に調べた結果があれば読んでおく(調べ直すのに 10 秒ほどかかるので、先にそれを出す)。
func New(opt Options) (_ *App, err error) {
	if opt.Data == "" {
		opt.Data, err = status.DefaultData()
	} else {
		opt.Data, err = filepath.Abs(opt.Data)
	}
	if err != nil {
		return nil, err
	}
	if opt.Cache == "" {
		d, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		opt.Cache = filepath.Join(d, "habu")
	}
	a := &App{opt: opt, icons: map[string]string{}, runs: runs.Open(filepath.Join(opt.Data, RunsDir))}
	a.loadSettings()
	var c cached
	if err := readJSON(a.cacheFile(), &c); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn("前に調べた結果を読めません", "err", err)
		}
	} else if c.Data == opt.Data {
		a.report = c.Report
		a.sortGroups() // 前に調べたあとで、並び替えているかもしれない
	}
	return a, nil
}

func (a *App) cacheFile() string { return filepath.Join(a.opt.Cache, "report.json") }

// State は今分かっていることを、調べ直さずに返す。
func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Version: a.opt.Version, Settings: a.settings, Language: a.language(a.settings), Report: a.report}
	if a.opt.Terminal != nil {
		s.Terminal = cmp.Or(a.opt.TerminalName, lang.T("ターミナル", "Terminal"))
	}
	if a.opt.LogErr != nil {
		s.Notice = lang.T("ログを残せません: ", "Logs can't be saved: ") + a.opt.LogErr.Error()
	}
	return s
}

// Refresh は全アプリを調べ直す。
func (a *App) Refresh() (*status.Report, error) {
	a.scan.Lock()
	defer a.scan.Unlock()
	a.mu.Lock()
	edits := a.edits
	a.mu.Unlock()
	start := time.Now()
	apps, err := status.Load(a.opt.Data)
	if err != nil {
		return nil, err
	}
	r := status.NewReport(a.opt.Data, apps)
	r.Found = status.Unregistered(apps)
	log.Info("調べ直しました", "apps", len(r.Apps), "time", time.Since(start).Round(time.Millisecond))
	for _, x := range r.Apps {
		if x.Error != "" {
			log.Warn("調べられませんでした", "name", x.Name, "err", x.Error)
		}
	}
	a.mu.Lock()
	current := a.edits == edits // 調べている間に登録が変わったら、前の登録の結果なので使わない
	if current {
		a.report = r
	}
	a.mu.Unlock()
	if !current {
		return r, nil
	}
	// 次に開いたときに先に出すためのもの。書けなくても今の表示には困らない
	if err := writeJSON(a.cacheFile(), cached{Data: a.opt.Data, Report: r}); err != nil {
		log.Warn("調べた結果を残せません", "err", err)
	}
	return r, nil
}

// Inspect は選んだフォルダと、その中で登録できるフォルダを調べる。
func (a *App) Inspect(dir string) (*status.Folder, error) {
	return status.InspectFolder(a.opt.Data, dir)
}

// AddProjects はプロジェクトを登録し、登録した形で返す。Git などの状態は調べない(Refresh で調べる)。
func (a *App) AddProjects(ps []status.Project) (added []status.Project, err error) {
	err = a.editProjects(func(data string) error {
		added, err = status.AddProjects(data, ps)
		return err
	})
	for _, p := range added {
		log.Notice("登録しました", "name", p.ID(), "dir", p.Dir)
	}
	return added, err
}

// Edited は EditProject の結果。
type Edited struct {
	Name   string         `json:"name"`   // 変えたあとの AppStatus.Name
	Report *status.Report `json:"report"` // 前に調べた結果の、登録してあることだけを変えたもの
}

// EditProject は app の登録を next に変える。
func (a *App) EditProject(app string, next status.Project) (*Edited, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	var p status.Project
	err = a.editProjects(func(data string) error {
		p, err = status.EditProject(data, s.Name, s.Dir, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	log.Notice("登録を変えました", "name", s.Name, "to", p.ID(), "dir", p.Dir)
	a.replace(s.Dir, func(x status.AppStatus) *status.AppStatus {
		x.Name, x.Category, x.Dir = p.ID(), p.Cat, p.Dir
		x.State, x.Summary, x.Release, x.Memo = p.State, p.Summary, p.Release, p.Memo
		x.Commands = p.Commands
		return &x
	})
	return &Edited{Name: p.ID(), Report: a.sortGroups()}, nil
}

// MoveGroup は、グループ group を before のすぐ上に動かし(before が空なら一番下)、前に調べた結果も並べ直して返す。
func (a *App) MoveGroup(group, before string) (*status.Report, error) {
	if err := a.editProjects(func(data string) error { return status.MoveGroup(data, group, before) }); err != nil {
		return nil, err
	}
	log.Info("グループを並び替えました", "group", group, "before", before)
	return a.sortGroups(), nil
}

// sortGroups は、前に調べた結果をグループの並び順に並べ直して返す。グループの中の順は変えない。
func (a *App) sortGroups() *status.Report {
	groups, err := status.Groups(a.opt.Data)
	if err != nil {
		log.Warn("グループの並び順を読めません", "err", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil || a.report == nil {
		return a.report
	}
	order := map[string]int{}
	for i, g := range groups {
		order[g] = i
	}
	at := func(x *status.AppStatus) int {
		if i, ok := order[x.Category]; ok {
			return i
		}
		return len(order)
	}
	r := *a.report // 画面に渡した Report は書き換えない
	r.Apps = slices.Clone(r.Apps)
	slices.SortStableFunc(r.Apps, func(x, y *status.AppStatus) int { return at(x) - at(y) })
	a.report = &r
	return a.report
}

// SetFavorite は app を、お気に入りにするか外し、変えた状態を返す。
func (a *App) SetFavorite(app string, on bool) (*status.AppStatus, error) {
	// 変える前の状態を、あとから画面に出さないように、同じアプリを調べている間は待つ
	d, err := a.detail(app, func(s *status.AppStatus, _ []string) (*status.Detail, error) {
		if err := a.editProjects(func(data string) error { return status.SetFavorite(data, s.Name, s.Dir, on) }); err != nil {
			return nil, err
		}
		out := *s
		out.Favorite = on
		return &status.Detail{App: &out}, nil
	})
	if err != nil {
		return nil, err
	}
	log.Info("お気に入りを変えました", "name", app, "on", on)
	return d.App, nil
}

// RemoveProject は app の登録を外し、前に調べた結果からも除いて返す。フォルダには触らない。
func (a *App) RemoveProject(app string) (*status.Report, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	if err := a.editProjects(func(data string) error { return status.RemoveProject(data, s.Name, s.Dir) }); err != nil {
		return nil, err
	}
	log.Notice("登録を削除しました", "name", s.Name, "dir", s.Dir)
	return a.replace(s.Dir, func(status.AppStatus) *status.AppStatus { return nil }), nil
}

// replace は前に調べた結果の、フォルダが dir のアプリを change の返すものに替える(nil なら除く)。
// 画面に渡した Report は書き換えず、写しを作る。
func (a *App) replace(dir string, change func(status.AppStatus) *status.AppStatus) *status.Report {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.report == nil {
		return nil
	}
	r := *a.report
	r.Apps = []*status.AppStatus{}
	for _, x := range a.report.Apps {
		if x.Dir == dir {
			x = change(*x)
		}
		if x != nil {
			r.Apps = append(r.Apps, x)
		}
	}
	a.report = &r
	return a.report
}

func (a *App) editProjects(edit func(data string) error) error {
	a.edit.Lock()
	defer a.edit.Unlock()
	if err := edit(a.opt.Data); err != nil {
		return err
	}
	a.mu.Lock()
	a.edits++
	a.mu.Unlock()
	return nil
}

// AddInbox は INBOX.md にメモを1つ足し、足したあとのメモを全部返す。
func (a *App) AddInbox(text string) ([]string, error) {
	a.edit.Lock()
	defer a.edit.Unlock()
	if err := status.AddInbox(a.opt.Data, text); err != nil {
		return nil, err
	}
	inbox := status.InboxOf(a.opt.Data)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.edits++ // 調べている途中のものには、このメモが入っていない
	if a.report != nil {
		r := *a.report
		r.Inbox = inbox
		a.report = &r
	}
	return inbox, nil
}

// OpenInbox は INBOX.md を、関連付けられたアプリで開く。
func (a *App) OpenInbox() error {
	return a.opt.Open(filepath.Join(a.opt.Data, status.InboxFile))
}

// checkTodo は、file が s の TODO.md か。画面から受け取ったパスを、そのまま読んだり書き換えたりしないため。
func checkTodo(s *status.AppStatus, file string) error {
	for _, t := range s.Todos {
		if t.File == file {
			return nil
		}
	}
	return fmt.Errorf(lang.T("%s の TODO.md ではありません: %s", "Not a TODO.md of %s: %s"), status.Title(s.Name), file)
}

// TodoEdited は TODO.md を書き換えた結果。
type TodoEdited struct {
	App   *status.AppStatus `json:"app"`   // 調べ直した状態
	Undo  int               `json:"undo"`  // UndoTodo に渡す番号。何も変わらなかったら 0
	Added bool              `json:"added"` // TODO.md を新しく作って git add した
	Note  string            `json:"note"`  // TODO.md を新しく作ったが、git add できなかった理由。無ければ空
}

// TodoSource は課題の文と、作業中かを、書いてあるままの形で、書ける欄と一緒に返す。
func (a *App) TodoSource(app, file string, ref status.TodoRef) (*status.TodoSourceText, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	if err := checkTodo(s, file); err != nil {
		return nil, err
	}
	return status.TodoSource(file, ref)
}

// AddTodo は app の TODO.md に課題を足す。at と place は、足す所(Todo.Sections)の番号と中身。
func (a *App) AddTodo(app, file string, at int, place status.TodoPlace, text status.TodoText) (*TodoEdited, error) {
	return a.editTodo(app, file, "足しました", func() (*status.TodoChange, error) { return status.AddTodo(file, at, place, text) })
}

// CreateTodo は、TODO.md の無い app に、課題が1つ入った TODO.md を作り、git add する。
func (a *App) CreateTodo(app string, text status.TodoText) (*TodoEdited, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	return a.editTodo(app, "", "作りました", func() (*status.TodoChange, error) { return status.CreateTodo(s.Dir, text) })
}

// SetTodo は課題の文と、作業中かを書き換える。
func (a *App) SetTodo(app, file string, ref status.TodoRef, edit status.TodoEdit) (*TodoEdited, error) {
	return a.editTodo(app, file, "書き換えました", func() (*status.TodoChange, error) { return status.SetTodo(file, ref, edit) })
}

// FinishTodo は課題を済みにする。行は残る。
func (a *App) FinishTodo(app, file string, ref status.TodoRef) (*TodoEdited, error) {
	return a.editTodo(app, file, "済みにしました", func() (*status.TodoChange, error) { return status.FinishTodo(file, ref) })
}

// ReopenTodo は済みの課題を、終わっていないものに戻す。
func (a *App) ReopenTodo(app, file string, ref status.TodoRef) (*TodoEdited, error) {
	return a.editTodo(app, file, "済みを取り消しました", func() (*status.TodoChange, error) { return status.ReopenTodo(file, ref) })
}

// RemoveTodo は課題を消す。済みのものも消せる。
func (a *App) RemoveTodo(app, file string, ref status.TodoRef) (*TodoEdited, error) {
	return a.editTodo(app, file, "消しました", func() (*status.TodoChange, error) { return status.RemoveTodo(file, ref) })
}

// UndoTodo は、最後の書き換えを元に戻す。id はその TodoEdited.Undo。
func (a *App) UndoTodo(id int) (*TodoEdited, error) {
	a.mu.Lock()
	u := a.undo
	a.mu.Unlock()
	if u == nil || u.id != id {
		return nil, errors.New(lang.T("もう元に戻せません", "This can no longer be undone"))
	}
	return a.editTodo(u.app, u.change.File, "元に戻しました", func() (*status.TodoChange, error) { return nil, u.change.Undo() })
}

// editTodo は edit で file を書き換え(空なら新しく作り)、app の課題を調べ直す。
func (a *App) editTodo(app, file, done string, edit func() (*status.TodoChange, error)) (*TodoEdited, error) {
	out := &TodoEdited{}
	// 書き換える前の課題を、あとから画面に出さないように、同じアプリを調べている間は待つ
	d, err := a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		if file != "" {
			if err := checkTodo(s, file); err != nil {
				return nil, err
			}
		}
		c, err := edit()
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		a.edits++ // 全部を調べている途中なら、書き換える前のものかもしれない
		a.undo = nil
		if c != nil {
			a.undoID++
			a.undo = &todoUndo{a.undoID, app, c}
			out.Undo, out.Added, out.Note = a.undoID, c.Added, c.Note
		}
		a.mu.Unlock()
		log.Info("TODO.md: "+done, "name", app)
		if out.Note != "" {
			log.Warn("TODO.md: "+out.Note, "name", app)
		}
		d, err := status.UpdatePart(s, status.PartTodos, dirs)
		if err != nil || d.App.Git == nil {
			return d, err
		}
		// コミットしていない TODO.md かどうかも変わる。調べられなくても、書き換えたことは伝える
		if w, err := status.UpdatePart(d.App, status.PartWork, dirs); err == nil {
			return w, nil
		}
		return d, nil
	})
	if err != nil {
		return nil, err
	}
	out.App = d.App
	return out, nil
}

// TodoCommitted は CommitTodo の結果。
type TodoCommitted struct {
	App  *status.AppStatus `json:"app"`  // 調べ直した状態
	Hash string            `json:"hash"` // 作ったコミット
}

// CommitTodo は app の TODO.md の1つだけをコミットし、app を調べ直す。ほかの変更はそのままで、push はしない。
func (a *App) CommitTodo(app, file string) (*TodoCommitted, error) {
	out := &TodoCommitted{}
	d, err := a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		if err := checkTodo(s, file); err != nil {
			return nil, err
		}
		hash, err := status.CommitTodo(file, a.Settings().CommitMessage)
		if err != nil {
			log.Warn("TODO.md をコミットしませんでした", "name", app, "err", err)
			return nil, err
		}
		log.Notice("TODO.md をコミットしました", "name", app, "hash", hash)
		out.Hash = hash
		a.mu.Lock()
		a.edits++ // 全部を調べている途中なら、コミットする前のものかもしれない
		a.mu.Unlock()
		return &status.Detail{App: status.Rescan(s, dirs)}, nil
	})
	if err != nil {
		return nil, err
	}
	out.App = d.App
	return out, nil
}

// OpenData はデータのフォルダを開く。projects.json が読めなくなったときに、控えから戻せるように。
func (a *App) OpenData() error {
	return a.opt.Open(a.opt.Data)
}

// 開く先
const (
	OpenClaude   = "claude"   // Claude のデスクトップアプリの Code で、そのフォルダの新しいセッションを開く
	OpenCode     = "code"     // VS Code
	OpenFolder   = "folder"   // エクスプローラー
	OpenGitHub   = "github"   // GitHub のページ
	OpenTerminal = "terminal" // Options.Terminal
)

// find は調べた結果から app(AppStatus.Name)を探す。画面から受け取るのは名前だけで、フォルダは受け取らない。
func (a *App) find(app string) (*status.AppStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.report != nil {
		for _, s := range a.report.Apps {
			if s.Name == app {
				return s, nil
			}
		}
	}
	return nil, fmt.Errorf(lang.T("アプリが見つかりません: %s", "Project not found: %s"), status.Title(app))
}

// Detail は1つのアプリの詳しい中身(変更したファイル)を調べる。版や課題も調べ直し、一覧のほうにも入れる。グラフは Update の PartGraph で調べる。
func (a *App) Detail(app string) (*status.Detail, error) {
	return a.detail(app, status.NewDetail)
}

// Update は Detail の part だけを調べ直す。origin からの取得はしない(先に Fetch を呼ぶ)。
func (a *App) Update(app string, part status.Part) (*status.Detail, error) {
	return a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		return status.UpdatePart(s, part, dirs)
	})
}

// lock は locks の dir の鍵を掛け、外す関数を返す。
func lock(locks *sync.Map, dir string) func() {
	one, _ := locks.LoadOrStore(dir, &sync.Mutex{})
	mu := one.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (a *App) detail(app string, scan func(s *status.AppStatus, dirs []string) (*status.Detail, error)) (*status.Detail, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	// 同じアプリの欄を続けて調べ直したときに、前の欄の結果をもとにする
	defer lock(&a.details, s.Dir)()
	if s, err = a.find(app); err != nil {
		return nil, err
	}
	var dirs []string
	for _, x := range a.State().Report.Apps {
		dirs = append(dirs, x.Dir)
	}
	d, err := scan(s, dirs)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// 画面に渡した Report を書き換えないように、写しの1つだけを入れ替える。調べている間に全体を調べ直していたら何もしない
	if a.report != nil {
		r := *a.report
		r.Apps = append([]*status.AppStatus{}, r.Apps...)
		for i, x := range r.Apps {
			if x == s {
				r.Apps[i] = d.App
				a.report = &r
			}
		}
	}
	return d, nil
}

// Fetch は origin の情報を取り直すだけで、調べ直さない(あとで Update を呼ぶ)。
func (a *App) Fetch(app string) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	defer lock(&a.fetches, s.Dir)()
	return status.Fetch(s.Dir)
}

// FetchQuiet は Fetch と同じだが、名前やパスワードを聞く画面を出さない。まとめて取得するときと、「ブランチ」を開いたときに使う。
func (a *App) FetchQuiet(app string) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	defer lock(&a.fetches, s.Dir)()
	return status.FetchQuiet(s.Dir)
}

// BranchDeleted は DeleteBranch の結果。
type BranchDeleted struct {
	App  *status.AppStatus `json:"app"`  // 調べ直した状態
	Hash string            `json:"hash"` // 消したブランチがあったコミット。ここに作り直せば元に戻る
}

// DeleteBranch は app の、消してよい(status.MergedBranch.Safe)手元のブランチを1つ消し、ブランチの欄を調べ直す。
func (a *App) DeleteBranch(app, branch string) (*BranchDeleted, error) {
	out := &BranchDeleted{}
	d, err := a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		hash, err := status.DeleteBranch(s.Dir, branch)
		if err != nil {
			log.Warn("ブランチを消しませんでした", "name", app, "branch", branch, "err", err)
			return nil, err
		}
		log.Notice("ブランチを消しました", "name", app, "branch", branch, "hash", hash)
		out.Hash = hash[:min(len(hash), 10)]
		return status.UpdatePart(s, status.PartBranches, dirs)
	})
	if err != nil {
		return nil, err
	}
	out.App = d.App
	return out, nil
}

// UpdateMain は app の手元の main を、取得してある origin の既定のブランチまで進め、ブランチの欄を調べ直す。
func (a *App) UpdateMain(app string) (*status.AppStatus, error) {
	d, err := a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		m, from, err := status.UpdateMain(s.Dir)
		if err != nil {
			log.Warn("手元の main を進めませんでした", "name", app, "err", err)
			return nil, err
		}
		if m != nil {
			log.Notice("手元の main を進めました", "name", app, "branch", m.Name, "to", m.Upstream, "commits", m.Behind, "from", from)
		}
		return status.UpdatePart(s, status.PartBranches, dirs)
	})
	if err != nil {
		return nil, err
	}
	return d.App, nil
}

// UpdateCurrent は app の今のブランチ branch を、取得してある origin の既定のブランチまで進める。
// 手元のファイルも変わるので、グラフのほかを全部調べ直して返す(グラフは Update の PartGraph で調べる)。push はしない。
func (a *App) UpdateCurrent(app, branch string) (*status.Detail, error) {
	return a.detail(app, func(s *status.AppStatus, dirs []string) (*status.Detail, error) {
		f, from, err := status.UpdateCurrent(s.Dir, branch)
		if err != nil {
			log.Warn("今のブランチを進めませんでした", "name", app, "branch", branch, "err", err)
			return nil, err
		}
		if f != nil {
			log.Notice("今のブランチを進めました", "name", app, "branch", f.Name, "to", f.Upstream, "commits", f.Behind, "from", from)
			a.mu.Lock()
			a.edits++ // 全部を調べている途中なら、進める前のものかもしれない
			a.mu.Unlock()
		}
		return status.NewDetail(s, dirs)
	})
}

// Commit は1つのコミットの中身を返す。
func (a *App) Commit(app, hash string) (*status.CommitDetail, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	return status.ShowCommit(s.Dir, hash)
}

// News は、from から今までに入った変更を返す。from は status.NewsOf のもの(空なら決めてもらう)。
func (a *App) News(app, from string) (*status.News, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	n, err := status.NewsOf(s.Dir, from)
	if err != nil {
		return nil, err
	}
	log.Info("変更点を調べました", "name", app, "from", n.From, "time", time.Since(start).Round(time.Millisecond))
	return n, nil
}

// OpenNews は app の変更点を、別のウィンドウで開く。
func (a *App) OpenNews(app string) error {
	if _, err := a.find(app); err != nil {
		return err
	}
	a.opt.OpenNews(app)
	return nil
}

// Diff は1つのファイルの差を返す。source は status.FromWork・status.FromPush・News.Source・コミットのハッシュ。
func (a *App) Diff(app, source string, file status.File) (*status.Diff, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	return status.FileDiff(s.Dir, source, file)
}

// Open は app を where で開く。where は Opener.ID か OpenGitHub。
func (a *App) Open(app, where string) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	if where == OpenTerminal && a.opt.Terminal != nil {
		return a.opt.Terminal(s.Dir)
	}
	if ok, err := a.run(where, s.Dir); ok {
		return err
	}
	t, err := target(s, where)
	if err != nil {
		return err
	}
	return a.opt.Open(t)
}

func target(s *status.AppStatus, where string) (string, error) {
	switch where {
	case OpenClaude:
		// https://support.claude.com/en/articles/14729294-open-claude-desktop-with-a-link
		return "claude://code/new?folder=" + strings.ReplaceAll(url.QueryEscape(s.Dir), "+", "%20"), nil
	case OpenCode:
		return codeURL(s.Dir), nil
	case OpenFolder:
		return s.Dir, nil
	case OpenGitHub:
		if s.Git == nil || s.Git.GitHub == "" {
			return "", fmt.Errorf(lang.T("%s は GitHub にありません", "%s is not on GitHub"), status.Title(s.Name))
		}
		return "https://github.com/" + s.Git.GitHub, nil
	}
	return "", fmt.Errorf(lang.T("知らない開き方です: %s", "Unknown way to open: %s"), where)
}

// codeURL は、フォルダかファイルを VS Code で開くリンク。
func codeURL(path string) string {
	u := url.URL{Scheme: "vscode", Host: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}
	return u.String()
}

func readJSON(file string, v any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSON は途中で止まっても壊れたファイルを残さないように、別名で書いてから置き換える。
func writeJSON(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
