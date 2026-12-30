// Package status は登録したアプリを見て回り、今の状態を調べる。
//
// 画面も `habu-cli status` も、ここで調べた同じ結果から作る。アプリのファイルで書き換えるのは、
// 画面で直した TODO.md の行だけ(todoedit.go)。Git は、新しく作った TODO.md を
// git add し(todoadd.go)、頼まれたときに TODO.md だけをコミットし(todocommit.go)、
// 消してよいブランチを消す(merged.go)だけ。
//
//	apps, err := status.Load(data)       // 全アプリの Git と課題
//	report := status.NewReport(data, apps) // 作業中のもの・枝・worktree まで調べて、JSON にできる形にする
package status

import (
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const (
	ProjectsFile = "projects.json" // 登録したアプリ。見て回るアプリは、すべてここに登録する(コードには持たない)
	InboxFile    = "INBOX.md"

	workers = 8 // 同時に調べるアプリの数
)

// TodoItem は開いている課題1つ。
type TodoItem struct {
	Mark   string // ⬜ 🔧 など。無ければ空
	Text   string // 課題の名前
	Detail string // 詳細の欄か、チェックボックスの続きの行。無ければ空
	Docs   string // 資料の欄。無ければ空
	Line   int    // 書いてある行(1から)。Key と同じく、書き換えられるものだけに入る
	Key    string // 行の中身を見分ける鍵(TodoRef)
	Row    bool   // 表の行
}

// App は1アプリ分の調べた結果。
type App struct {
	Cat, Name string // グループ・グループ込みの名前(Apps/shop)
	Dir       string
	Missing   bool // フォルダが見つからない。調べたことは入らない

	State, Summary, Release, Memo string // 人が書いたもの(Project と同じ)
	Favorite                      bool   // お気に入り
	Commands                      []Command

	GitInfo
	Tech   []string // scanSetup で入る
	Agents int      // ルートの AGENTS.md のバイト数。無ければ -1
	Readme string   // ルートの README.md の名前。無ければ空

	Todos []*TodoFile

	Setup *SetupInfo // scanSetup で入る

	Nested map[string]bool // 中にある別のアプリとリポジトリのフォルダ(鍵は dirKey)。ここでは数えない
	repos  []string        // 中にある別のリポジトリ。登録していないものも入る
}

// isNested は、dir が a の中にある別のアプリのフォルダか。
func (a *App) isNested(dir string) bool { return a.Nested[dirKey(dir)] }

// GitInfo は、Load で調べる分の Git の状態。作業中かどうかなどは NewReport で調べる。
type GitInfo struct {
	Git     bool
	Remote  string // origin の URL
	Remotes []Remote
	GitHub  string // owner/repo
	Last    string // 最後のコミットの日(YYYY-MM-DD)。Git で管理していなければ、一番新しいファイルの日
}

// TodoFile は TODO.md 1つ分。アプリ直下と、1つ下のフォルダ(サブプロジェクト)のものを読む。
type TodoFile struct {
	Label string // Projects/notes / Projects/builder/log
	File  string
	Kind  string // table / checkbox / heading / bullet / free
	Items []TodoItem
	Done  []TodoItem // 済みにして残してあるもの

	Places []TodoPlace // 課題を足せる所。書き換えられない形なら無い
}

// TodoFields は、課題の名前のほかに書ける欄。
type TodoFields struct {
	HasDetail bool `json:"hasDetail"`
	HasDocs   bool `json:"hasDocs"`
}

// TodoPlace は課題を足せる所。
type TodoPlace struct {
	Title string `json:"title"` // すぐ上の見出し。無ければ空
	Box   bool   `json:"box"`   // チェックボックス。詳細に改行を書ける
	TodoFields
}

// DefaultData は、いつも使うデータのフォルダ(Windows なら %APPDATA%\habu)。
func DefaultData() (string, error) {
	d, err := os.UserConfigDir()
	return filepath.Join(d, "habu"), err
}

// Load は、データのフォルダ data に登録した全アプリを、グループの順・最終更新の新しい順に並べて返す。
// projects.json におかしい所が1つでもあればエラーにする(読めたものだけ返すと、そのアプリが消えたように見えるため)。
// フォルダが見つからないアプリは Missing にして返す。
func Load(data string) ([]*App, error) {
	f, err := readProjects(data)
	if err != nil {
		return nil, err
	}

	catOrder := map[string]int{}
	for i, g := range groupOrder(f.Groups, f.Projects) {
		catOrder[g] = i
	}
	var apps []*App
	for _, p := range f.Projects {
		apps = append(apps, &App{Cat: p.Cat, Name: p.ID(), Dir: p.Dir, Missing: !isDir(p.Dir),
			State: p.State, Summary: p.Summary, Release: p.Release, Memo: p.Memo, Favorite: p.Favorite, Commands: p.Commands})
	}
	markNested(apps)
	each(apps, scan)
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].Cat != apps[j].Cat {
			return catOrder[apps[i].Cat] < catOrder[apps[j].Cat]
		}
		if apps[i].Last != apps[j].Last {
			return apps[i].Last > apps[j].Last
		}
		return apps[i].Name < apps[j].Name
	})
	return apps, nil
}

// each は apps のそれぞれに f を、workers 個ずつ並べて動かす。f は渡されたアプリだけを書き換えること。
func each[T any](xs []T, f func(T)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for _, x := range xs {
		wg.Add(1)
		sem <- struct{}{}
		go func(x T) {
			defer func() { <-sem; wg.Done() }()
			f(x)
		}(x)
	}
	wg.Wait()
}
