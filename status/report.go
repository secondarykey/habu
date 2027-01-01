package status

// 「今どうなっているか」を、画面や AI が読む形(JSON)にまとめる。
// Load で調べたことに、変更したファイル・取り込んでいない枝・worktree・origin との差を足す。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/secondarykey/habu/lang"
)

// StaleDays 日より長く動いていないアプリの未コミット・未push は、作業中ではなく「放置中」とみなす。
const StaleDays = 30

// Group はアプリの分け方。
type Group string

const (
	Doing Group = "doing" // 作業途中: 🔧 の課題がある。または最近のもので、未コミット・取り込んでいない枝がある
	Push  Group = "push"  // push 待ち: 途中のものは無く、origin に無いコミットがある
	Stale Group = "stale" // 放置中: StaleDays 日より長く動いていないのに、未コミット・未push・取り込んでいない枝がある
	Clean Group = "clean" // 残っているものは無い
	NoGit Group = "noGit" // Git で管理していない
	Error Group = "error" // フォルダが見つからないか、Git の状態を調べられなかった(理由は AppStatus.Error)
)

// Report は画面と `habu-cli status --json` に出すもの。
type Report struct {
	Generated time.Time    `json:"generated"`
	Apps      []*AppStatus `json:"apps"`  // Load と同じ並び
	Inbox     []string     `json:"inbox"` // INBOX.md の、どのアプリか決まっていないメモ
	Found     []Found      `json:"found"` // まだ登録していないリポジトリ(Unregistered)
}

// AppStatus は1アプリ分。
type AppStatus struct {
	Name         string     `json:"name"`     // グループ込みの名前(Apps/shop)
	Category     string     `json:"category"` // グループ
	Dir          string     `json:"dir"`
	Group        Group      `json:"group"`
	State        string     `json:"state"`    // 人が書いた状態
	Summary      string     `json:"summary"`  // 同じく概要
	Release      string     `json:"release"`  // 同じく公開先
	Memo         string     `json:"memo"`     // 同じくメモ
	Favorite     bool       `json:"favorite"` // お気に入りか
	Commands     []Command  `json:"commands"` // 画面のボタンで動かすコマンド
	Tech         []string   `json:"tech"`     // 使っている技術
	Setup        *SetupInfo `json:"setup"`    // 版・ビルド・.github。フォルダが見つからなければ中は空
	Agents       int        `json:"agents"`   // ルートの AGENTS.md のバイト数。無ければ -1
	Readme       string     `json:"readme"`   // ルートの README.md の名前。無ければ空
	LastActivity *time.Time `json:"lastActivity"`
	Git          *GitStatus `json:"git"` // Git で管理していなければ null
	Todos        []Todo     `json:"todos"`
	Error        string     `json:"error,omitempty"`
	Missing      bool       `json:"missing,omitempty"` // Error の理由が、登録したフォルダが見つからないこと(移したか、名前を変えた)
}

// GitStatus は今チェックアウトしているブランチから見た状態。
type GitStatus struct {
	Branch     string         `json:"branch"`  // ブランチに居なければ空
	Remote     string         `json:"remote"`  // origin の URL。無ければ空
	Remotes    []Remote       `json:"remotes"` // すべてのリモート。origin があれば先頭
	GitHub     string         `json:"github"`
	LastCommit *Commit        `json:"lastCommit"`
	FetchedAt  *time.Time     `json:"fetchedAt"` // origin の情報を最後に取得した時刻。記録が無ければ null
	Unpushed   *int           `json:"unpushed"`  // origin のどのブランチにも無いコミットの数。リモートが無ければ null
	Upstream   string         `json:"upstream"`  // Ahead・Behind の比べる相手。無ければ空
	Ahead      int            `json:"ahead"`
	Behind     int            `json:"behind"`
	Changes    []Change       `json:"changes"`   // 未コミットの変更
	Main       *MainBranch    `json:"main"`      // origin の既定のブランチより古い、手元の同じ名前のブランチ。古くなければ null
	Forward    *Forward       `json:"forward"`   // origin の既定のブランチまで、そのまま進められる今のブランチ。進める分が無いか、自分だけのコミットがあれば null
	Unmerged   []Branch       `json:"unmerged"`  // 今のブランチにも origin の既定のブランチにも入っていないコミットを持つ、ほかのブランチ
	Merged     []MergedBranch `json:"merged"`    // 取り込み済みの、ほかのブランチ
	Worktrees  []Worktree     `json:"worktrees"` // このフォルダのほかの作業ツリー
}

type Commit struct {
	Hash    string    `json:"hash"`
	Time    time.Time `json:"time"`
	Subject string    `json:"subject"`
}

// Change は未コミットの変更1つ。Status は git status --porcelain の2文字(" M"・"??" など)。
type Change struct {
	Status string `json:"status"`
	Path   string `json:"path"`
}

type Branch struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"` // 入っていないコミットの数(マージと、同じ中身で入っているものは除く)
	Last    Commit `json:"last"`
}

type Worktree struct {
	Path         string `json:"path"`
	Branch       string `json:"branch"` // ブランチに居なければ空
	Head         string `json:"head"`
	Missing      bool   `json:"missing"`      // フォルダがもう無い(git worktree prune で片付く)
	Changes      int    `json:"changes"`      // 未コミットの変更の数
	LooseCommits int    `json:"looseCommits"` // どのブランチからも辿れないコミットの数。worktree を消すと失われる
}

// Todo は TODO.md 1つ分の課題。
type Todo struct {
	Label string     `json:"label"` // /do で指すときの名前(Projects/builder/log など)
	File  string     `json:"file"`
	Free  bool       `json:"free"`           // 自由形式で項目を拾えない。File を直接読む
	Items []TodoLine `json:"items"`          // 終わっていないもの
	Done  []TodoLine `json:"done,omitempty"` // 済みにして残してあるもの。habu-cli では出さない

	Sections []TodoPlace `json:"sections"` // 画面から課題を足せる所。画面から書き換えられない形なら空
}

type TodoLine struct {
	Number int    `json:"number"` // /do アプリ 番号 の番号。済みなら 0
	Doing  bool   `json:"doing"`  // 🔧 作業中
	Mark   string `json:"mark"`
	Text   string `json:"text"`   // 課題の名前
	Detail string `json:"detail"` // 詳細。複数行のこともある。無ければ空
	Docs   string `json:"docs"`   // 資料。無ければ空

	Row     bool `json:"row"` // 表の行。文は1行だけ
	TodoRef      // 画面から書き換えられない形なら空
}

// NewReport は Load で得た apps から Report を作る。data は INBOX.md のあるフォルダ。Found は呼ぶ側で入れる。
func NewReport(data string, apps []*App) *Report {
	return newReport(data, apps, time.Now())
}

func newReport(data string, apps []*App, now time.Time) *Report {
	r := &Report{Generated: now.Truncate(time.Second), Apps: []*AppStatus{}, Inbox: InboxOf(data), Found: []Found{}}
	type job struct {
		app *App
		out *AppStatus
	}
	var jobs []job
	for _, a := range apps {
		s := &AppStatus{Name: a.Name, Category: a.Cat, Dir: a.Dir, State: a.State, Summary: a.Summary,
			Release: a.Release, Memo: a.Memo, Favorite: a.Favorite, Commands: a.Commands}
		s.setFiles(a)
		r.Apps = append(r.Apps, s)
		jobs = append(jobs, job{a, s})
	}
	each(jobs, func(j job) {
		j.out.scanWork(j.app, now)
		if j.app.Setup == nil {
			j.app.scanSetup()
		}
		j.out.setFiles(j.app)
	})
	return r
}

// setFiles は、a の Git の状態のほかを s に写す。
func (s *AppStatus) setFiles(a *App) {
	s.Tech, s.Setup, s.Agents, s.Readme, s.Todos = a.Tech, a.Setup, a.Agents, a.Readme, todosOf(a)
}

// InboxOf は、データのフォルダ data の INBOX.md のメモ。無ければ空。
func InboxOf(data string) []string {
	out := []string{}
	for _, x := range Inbox(filepath.Join(data, InboxFile)) {
		out = append(out, CleanText(x))
	}
	return out
}

func todosOf(a *App) []Todo {
	out := []Todo{}
	for _, t := range a.Todos {
		x := Todo{Label: t.Label, File: t.File, Free: t.Kind == "free", Items: []TodoLine{}, Sections: append([]TodoPlace{}, t.Places...)}
		for i, it := range t.Items {
			x.Items = append(x.Items, todoLine(i+1, it))
		}
		for _, it := range t.Done {
			x.Done = append(x.Done, todoLine(0, it))
		}
		out = append(out, x)
	}
	return out
}

func todoLine(n int, it TodoItem) TodoLine {
	return TodoLine{Number: n, Doing: it.Mark == doingMark, Mark: it.Mark, Text: CleanText(it.Text), Detail: CleanText(it.Detail), Docs: docsText(it.Docs), Row: it.Row, TodoRef: TodoRef{it.Line, it.Key}}
}

// docsText は資料の欄を読める形にする。リンクは行き先も残す。
func docsText(s string) string {
	return CleanText(mdLinkRe.ReplaceAllStringFunc(s, func(l string) string {
		i := strings.LastIndex(l, "](")
		name, to := l[1:i], l[i+2:len(l)-1]
		if strings.Trim(name, "`") == to {
			return to
		}
		return name + "(" + to + ")"
	}))
}

// DoingItems は 🔧 作業中の課題。
func (s *AppStatus) DoingItems() (out []TodoLine) {
	for _, t := range s.Todos {
		for _, it := range t.Items {
			if it.Doing {
				out = append(out, it)
			}
		}
	}
	return
}

func (s *AppStatus) scanWork(a *App, now time.Time) {
	var last time.Time
	touch := func(t time.Time) {
		if t.After(last) {
			last = t
		}
	}
	if a.Missing {
		s.Group, s.Missing, s.Error = Error, true, lang.T("フォルダが見つかりません: ", "Folder not found: ")+a.Dir
		return
	}
	if a.Git {
		changes, err := changesOf(a.Dir, touch)
		var g *GitStatus
		if err == nil {
			g, err = gitStatus(a, changes, touch)
		}
		if err != nil {
			// 調べられなかったものを「変更なし」に見せない
			s.Group, s.Error = Error, err.Error()
			return
		}
		s.Git = g
	} else if t, err := time.ParseInLocation("2006-01-02", a.Last, time.Local); err == nil {
		touch(t)
	}
	if !last.IsZero() {
		last = last.Local()
		s.LastActivity = &last
	}
	s.Group = s.group(now)
}

func (s *AppStatus) group(now time.Time) Group {
	if len(s.DoingItems()) > 0 {
		return Doing
	}
	g := s.Git
	if g == nil {
		return NoGit
	}
	half := len(g.Changes) > 0 || len(g.Unmerged) > 0
	for _, w := range g.Worktrees {
		half = half || w.Changes > 0 || w.LooseCommits > 0
	}
	unpushed := g.Unpushed != nil && *g.Unpushed > 0
	recent := s.LastActivity != nil && now.Sub(*s.LastActivity) <= StaleDays*24*time.Hour
	switch {
	case !half && !unpushed:
		return Clean
	case !recent:
		return Stale
	case half:
		return Doing
	}
	return Push
}

// gitStatus は a のリポジトリを詳しく調べる。changes は changesOf で調べたもの。touch には、最後に動いた時刻の候補を渡す。
func gitStatus(a *App, changes []Change, touch func(time.Time)) (*GitStatus, error) {
	dir := a.Dir
	g := &GitStatus{Remote: a.Remote, Remotes: a.Remotes, GitHub: a.GitHub, Changes: changes, Unmerged: []Branch{}, Merged: []MergedBranch{}, Worktrees: []Worktree{}}
	g.Branch, _ = git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if fi, err := os.Stat(filepath.Join(dir, ".git", "FETCH_HEAD")); err == nil && fi.Size() > 0 { // 取得に失敗すると空になる
		t := fi.ModTime().Truncate(time.Second)
		g.FetchedAt = &t
	}
	if _, err := git(dir, "rev-parse", "--verify", "-q", "HEAD^{commit}"); err != nil {
		return g, nil // まだコミットが1つも無い
	}
	s, err := gitRaw(dir, "log", "-1", "--format=%h%x00%ct%x00%s")
	if err != nil {
		return nil, err
	}
	c := parseCommit(strings.TrimSpace(s))
	g.LastCommit = &c
	touch(c.Time)

	if g.Remote != "" {
		n, err := countCommits(dir, "HEAD", "--not", "--remotes=origin")
		if err != nil {
			return nil, err
		}
		g.Unpushed = &n
		g.Upstream = upstreamOf(dir, g.Branch)
		if g.Upstream != "" {
			if s, err := git(dir, "rev-list", "--left-right", "--count", g.Upstream+"...HEAD"); err == nil {
				fmt.Sscan(s, &g.Behind, &g.Ahead)
			}
		}
	}
	return g, g.scanOthers(dir, touch)
}

// scanOthers は、ほかのブランチと作業ツリー、手元の main と今のブランチの遅れを調べて g に入れる。g.Branch を先に調べておくこと。
func (g *GitStatus) scanOthers(dir string, touch func(time.Time)) error {
	g.Unmerged, g.Merged, g.Worktrees = []Branch{}, []MergedBranch{}, []Worktree{}
	if err := g.scanBranches(dir, touch); err != nil {
		return err
	}
	if err := g.scanWorktrees(dir, touch); err != nil {
		return err
	}
	g.markWorktrees()
	base := defaultBranch(dir)
	if err := g.scanMain(dir, base); err != nil {
		return err
	}
	return g.scanForward(dir, base)
}

// upstreamOf は比べる相手。追跡ブランチ → origin の同じ名前 → origin の既定のブランチの順に、あるものを使う。
func upstreamOf(dir, branch string) string {
	if u, err := git(dir, "rev-parse", "--abbrev-ref", "@{u}"); err == nil && u != "" {
		return u
	}
	if branch != "" && refExists(dir, "refs/remotes/origin/"+branch) {
		return "origin/" + branch
	}
	return defaultBranch(dir)
}

// defaultBranch は origin の既定のブランチ。分からなければ空。
func defaultBranch(dir string) string {
	if u, err := git(dir, "rev-parse", "--abbrev-ref", "origin/HEAD"); err == nil && u != "origin/HEAD" {
		return u
	}
	for _, b := range []string{"main", "master"} {
		if refExists(dir, "refs/remotes/origin/"+b) {
			return "origin/" + b
		}
	}
	return ""
}

func refExists(dir, ref string) bool {
	_, err := git(dir, "rev-parse", "--verify", "-q", ref+"^{commit}")
	return err == nil
}

// scanBranches は、今のブランチのほかの手元のブランチを、取り込み前(Unmerged)と取り込み済み(Merged)に分けて、新しい順に g に入れる。
func (g *GitStatus) scanBranches(dir string, touch func(time.Time)) error {
	all, err := localBranches(dir)
	if err != nil {
		return err
	}
	others := slices.DeleteFunc(slices.Clone(all), func(b localBranch) bool { return b.current })
	if len(others) == 0 {
		return nil
	}
	name, tip := "HEAD", "" // ブランチに居ないとき
	if i := slices.IndexFunc(all, func(b localBranch) bool { return b.current }); i >= 0 {
		name, tip = all[i].name, all[i].tip
	} else if tip, err = commitOf(dir, "HEAD"); err != nil {
		return err
	}
	head, err := holderOf(dir, name, tip)
	if err != nil {
		return err
	}
	// 既定のブランチ。origin のものと、手元の同じ名前のもの
	var defaults []*holder
	base := defaultBranch(dir)
	if base != "" {
		tip, err := commitOf(dir, "refs/remotes/"+base)
		if err != nil {
			return err
		}
		h, err := holderOf(dir, base, tip)
		if err != nil {
			return err
		}
		defaults = append(defaults, h)
	}
	main := ""
	for _, n := range []string{strings.TrimPrefix(base, "origin/"), "main", "master"} {
		i := slices.IndexFunc(all, func(b localBranch) bool { return b.name == n })
		if i < 0 {
			continue
		}
		main = n
		h := head
		if n != head.name {
			if h, err = holderOf(dir, n, all[i].tip); err != nil {
				return err
			}
		}
		defaults = append(defaults, h)
		break
	}
	for _, b := range others {
		if !head.merged[b.name] {
			// --cherry-pick: 同じ変更がリベースなどで別のコミットとして入っていれば、取り込んだとみなす
			args := []string{"--cherry-pick", "--right-only", "--no-merges", "HEAD...refs/heads/" + b.name}
			if base != "" {
				args = append(args, "^refs/remotes/"+base)
			}
			n, err := countCommits(dir, args...)
			if err != nil {
				return err
			}
			if n > 0 {
				touch(b.last.Time)
				g.Unmerged = append(g.Unmerged, Branch{Name: b.name, Commits: n, Last: b.last})
				continue
			}
		}
		if b.name == main {
			continue
		}
		m, err := b.mergedInto(dir, defaults, head)
		if err != nil {
			return err
		}
		g.Merged = append(g.Merged, m)
	}
	return nil
}

// scanWorktrees は dir 以外の作業ツリーを g に入れる。
func (g *GitStatus) scanWorktrees(dir string, touch func(time.Time)) error {
	s, err := gitRaw(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	self, _ := os.Stat(dir)
	for _, block := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		var w Worktree
		bare := false
		for _, l := range strings.Split(block, "\n") {
			k, v, _ := strings.Cut(l, " ")
			switch k {
			case "worktree":
				w.Path = filepath.FromSlash(v)
			case "HEAD":
				w.Head = v[:min(len(v), 7)]
			case "branch":
				w.Branch = strings.TrimPrefix(v, "refs/heads/")
			case "bare":
				bare = true
			}
		}
		if w.Path == "" || bare {
			continue
		}
		fi, err := os.Stat(w.Path)
		if err == nil && os.SameFile(self, fi) {
			continue
		}
		// .git の無いフォルダで git を動かすと、外側のリポジトリの状態が返ってくるので、無いものとして扱う
		if w.Missing = err != nil || !isRepo(w.Path); !w.Missing {
			ch, err := changesOf(w.Path, touch)
			if err != nil {
				return err
			}
			w.Changes = len(ch)
		}
		if w.Branch == "" && w.Head != "" {
			if w.LooseCommits, err = countCommits(dir, w.Head, "--not", "--branches", "--remotes", "--tags"); err != nil {
				return err
			}
		}
		g.Worktrees = append(g.Worktrees, w)
	}
	sort.SliceStable(g.Worktrees, func(i, j int) bool { return g.Worktrees[i].Path < g.Worktrees[j].Path })
	return nil
}

// changesOf は未コミットの変更を返し、変わったファイルの更新時刻を touch に渡す。
//
// TODO.md の時刻は渡さない。habu から全アプリの TODO.md へ課題を足すことがあり、
// それだけで長く触っていないアプリが作業中に見えてしまうため。
func changesOf(dir string, touch func(time.Time)) ([]Change, error) {
	s, err := gitRaw(dir, "status", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	out := []Change{}
	fields := strings.Split(s, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		c := Change{Status: f[:2], Path: f[3:]}
		out = append(out, c)
		if strings.ContainsAny(c.Status, "RC") {
			i++ // 名前を変えたものは、次に元の名前が続く
		}
		if strings.EqualFold(filepath.Base(c.Path), "TODO.md") {
			continue
		}
		if fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(c.Path))); err == nil {
			touch(fi.ModTime().Truncate(time.Second))
		}
	}
	return out, nil
}

func countCommits(dir string, args ...string) (int, error) {
	s, err := gitRaw(dir, append([]string{"rev-list", "--count"}, args...)...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(s))
}

// parseCommit は「ハッシュ NUL 時刻(unix) NUL 件名」を読む。
func parseCommit(s string) Commit {
	f := strings.SplitN(s, "\x00", 3)
	for len(f) < 3 {
		f = append(f, "")
	}
	sec, _ := strconv.ParseInt(f[1], 10, 64)
	return Commit{Hash: f[0], Time: time.Unix(sec, 0), Subject: f[2]}
}

// gitRaw は git と違い、出力をそのまま返し、失敗したときは git の言い分をエラーに入れる。
func gitRaw(dir string, args ...string) (string, error) { return gitInput(dir, "", args...) }

// gitInput は gitRaw と同じで、input を標準入力に渡す。引数の長さの上限を超えそうな、たくさんのハッシュを渡すときに使う。
func gitInput(dir, input string, args ...string) (string, error) {
	cmd := gitCommand(append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	b, err := cmd.Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		return "", fmt.Errorf("git %s: %s", args[0], msg)
	}
	return string(b), nil
}
