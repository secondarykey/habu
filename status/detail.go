package status

// 1つのアプリの詳しい中身(グラフ・変更したファイル・diff)。画面でそのアプリを開いたときだけ調べる。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
)

// Detail は1つのアプリの詳しい中身。調べなかった欄は null。
type Detail struct {
	App    *AppStatus `json:"app"` // 調べ直した状態
	Graph  *Graph     `json:"graph"`
	Work   []File     `json:"work"`   // 未コミット
	Push   []File     `json:"push"`   // 未push のもの
	Pushes bool       `json:"pushes"` // origin に無いコミットがある(差し引きで Push が空でも true)
}

// File は変更したファイル1つ。
type File struct {
	Path      string `json:"path"`
	Old       string `json:"old"`    // 名前を変えたなら元の名前
	Status    string `json:"status"` // A / M / D / R、未コミットの新しいものは ??
	Add       int    `json:"add"`
	Del       int    `json:"del"`
	Binary    bool   `json:"binary"`
	Generated bool   `json:"generated"` // 自動で書き換わるファイル
}

// CommitDetail は1つのコミットの中身。
type CommitDetail struct {
	Commit Commit `json:"commit"`
	Author string `json:"author"`
	Body   string `json:"body"`  // 件名を除いた本文
	Files  []File `json:"files"` // マージなら、最初の親との差
}

// Diff は1つのファイルの差。
type Diff struct {
	Lines []string `json:"lines"` // 「@@」から後ろ
	Cut   bool     `json:"cut"`   // 長いので途中までにした
	Note  string   `json:"note"`  // Lines を出さない理由
}

const (
	diffLines = 300 // これより長い差は途中まで
	diffWidth = 500 // これより長い行も途中まで(文字数)

	fetchTimeout = 90 * time.Second
)

// 自動で書き換わるファイル。行数だけ出す
var generatedRe = regexp.MustCompile(`(^|/)(package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|go\.sum|Cargo\.lock|poetry\.lock|uv\.lock)$`)

// Rescan は s のアプリ1つを調べ直したものを返す。人が書いたもの(概要など)は前のまま。s は変えない。
// dirs は登録した全アプリのフォルダ。
func Rescan(s *AppStatus, dirs []string) *AppStatus {
	a := &App{Name: s.Name, Dir: s.Dir, Missing: !isDir(s.Dir)}
	out := *s
	out.Error, out.Missing, out.Git, out.LastActivity = "", false, nil, nil
	now := time.Now()
	files := func() error {
		a.markNested(dirs)
		a.scanFiles()
		a.scanSetup()
		return nil
	}
	work := func() error {
		out.scanWork(a, now)
		return nil
	}
	if !a.Missing {
		a.GitInfo = gitState(a.Dir)
	}
	if a.Git {
		together(files, work)
	} else { // 最後に動いた日を、ファイルから調べる
		files()
		work()
	}
	out.setFiles(a)
	if out.Error == "" {
		out.Group = out.group(now) // 新しい課題で決め直す
	}
	return &out
}

// NewDetail は s のアプリを詳しく調べる。dirs は Rescan と同じ。
// 時間のかかるグラフは調べない(Detail.Graph は nil)。要るときに UpdatePart の PartGraph で調べる。
func NewDetail(s *AppStatus, dirs []string) (*Detail, error) {
	app := Rescan(s, dirs)
	d := &Detail{App: app, Work: []File{}, Push: []File{}}
	g := app.Git
	if g == nil {
		return d, nil
	}
	// git を何度も起動するので、互いに関わらないものは同時に調べる
	return d, together(
		func() (err error) {
			d.Work, err = workFiles(s.Dir, g)
			return
		},
		func() error { return d.scanPush(s.Dir, g) },
	)
}

func (d *Detail) scanGraph(dir string, g *GitStatus) (err error) {
	d.Graph, err = graphOf(dir, g)
	return
}

func (d *Detail) scanPush(dir string, g *GitStatus) error {
	d.Push = []File{}
	if g.Unpushed == nil || *g.Unpushed == 0 {
		return nil
	}
	d.Pushes = true
	from, err := pushedBase(dir)
	if err != nil {
		return err
	}
	d.Push, err = diffFiles(dir, from, "HEAD")
	return err
}

func together(jobs ...func() error) error {
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, job := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = job()
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// pushedBase は、今のブランチの線の上で origin にある一番新しいコミット。1つも無ければ空のツリー。
func pushedBase(dir string) (string, error) {
	n, err := countCommits(dir, "--first-parent", "HEAD", "--not", "--remotes=origin")
	if err != nil {
		return "", err
	}
	if h, err := git(dir, "rev-parse", "--verify", "-q", fmt.Sprintf("HEAD~%d^{commit}", n)); err == nil {
		return h, nil
	}
	return emptyTree(dir)
}

func emptyTree(dir string) (string, error) {
	cmd := gitCommand("-C", dir, "hash-object", "-t", "tree", "--stdin")
	cmd.Stdin = strings.NewReader("")
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}

// workFiles は未コミットのファイル。ステージしたかどうかは分けず、HEAD との差で出す。
func workFiles(dir string, g *GitStatus) ([]File, error) {
	if len(g.Changes) == 0 {
		return []File{}, nil
	}
	head := "HEAD"
	if g.LastCommit == nil && !refExists(dir, head) {
		var err error
		if head, err = emptyTree(dir); err != nil {
			return nil, err
		}
	}
	out, err := diffFiles(dir, head, "")
	if err != nil {
		return nil, err
	}
	for _, c := range g.Changes {
		if c.Status == "??" {
			out = append(out, File{Path: c.Path, Status: "??", Generated: generatedRe.MatchString(c.Path)})
		}
	}
	return out, nil
}

// diffArgs は差を取る git の引数。to が空なら作業中のファイルと比べる。
// リポジトリの設定にある外の差分ツールは動かさない。
func diffArgs(from, to string, more ...string) []string {
	args := append([]string{"-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M"}, more...)
	args = append(args, from)
	if to != "" {
		args = append(args, to)
	}
	return args
}

func diffFiles(dir, from, to string) ([]File, error) {
	s, err := gitRaw(dir, append(diffArgs(from, to, "--raw", "--numstat", "-z", "--abbrev"), "--")...)
	if err != nil {
		return nil, err
	}
	return parseFiles(s), nil
}

// parseFiles は git diff --raw --numstat -z を読む。
//
//	:100644 100644 abc def M NUL パス NUL          (R なら 元 NUL 先 NUL)
//	追加 TAB 削除 TAB パス NUL                      (R なら 追加 TAB 削除 TAB NUL 元 NUL 先 NUL)
func parseFiles(s string) []File {
	out := []File{}
	index := map[string]int{}
	f := strings.Split(s, "\x00")
	for i := 0; i < len(f); i++ {
		if strings.HasPrefix(f[i], ":") {
			h := strings.Fields(f[i])
			st := h[len(h)-1][:1]
			x := File{Status: st}
			if (st == "R" || st == "C") && i+2 < len(f) {
				x.Old, x.Path = f[i+1], f[i+2]
				i += 2
			} else if i+1 < len(f) {
				x.Path = f[i+1]
				i++
			}
			x.Generated = generatedRe.MatchString(x.Path)
			index[x.Path] = len(out)
			out = append(out, x)
			continue
		}
		c := strings.SplitN(f[i], "\t", 3)
		if len(c) != 3 {
			continue
		}
		path := c[2]
		if path == "" && i+2 < len(f) {
			path = f[i+2]
			i += 2
		}
		if k, ok := index[path]; ok {
			out[k].Binary = c[0] == "-"
			out[k].Add, _ = strconv.Atoi(c[0])
			out[k].Del, _ = strconv.Atoi(c[1])
		}
	}
	return out
}

var hashRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

func checkHash(h string) error {
	if !hashRe.MatchString(h) {
		return fmt.Errorf(lang.T("コミットの書き方が違います: %q", "Not a commit hash: %q"), h)
	}
	return nil
}

// ShowCommit は1つのコミットの中身を返す。
func ShowCommit(dir, hash string) (*CommitDetail, error) {
	if err := checkHash(hash); err != nil {
		return nil, err
	}
	s, err := gitRaw(dir, "log", "-1", "--format=%h%x00%ct%x00%s%x00%an%x00%b", hash)
	if err != nil {
		return nil, err
	}
	f := strings.SplitN(s, "\x00", 5)
	if len(f) != 5 {
		return nil, fmt.Errorf(lang.T("コミットを読めません: %s", "Could not read commit %s"), hash)
	}
	c := &CommitDetail{Commit: parseCommit(strings.Join(f[:3], "\x00")), Author: f[3], Body: strings.TrimSpace(strings.ReplaceAll(f[4], "\r\n", "\n"))}
	from, err := parentOf(dir, hash)
	if err != nil {
		return nil, err
	}
	c.Files, err = diffFiles(dir, from, hash)
	return c, err
}

func parentOf(dir, hash string) (string, error) {
	if h, err := git(dir, "rev-parse", "--verify", "-q", hash+"^1^{commit}"); err == nil {
		return h, nil
	}
	return emptyTree(dir)
}

// どことどこの差か
const (
	FromWork = "work" // 未コミット
	FromPush = "push" // 未push のもの。ほかはコミットのハッシュ
)

// FileDiff は1つのファイルの差を返す。source は FromWork・FromPush・FromSince とコミット・コミットのハッシュ。
func FileDiff(dir, source string, f File) (*Diff, error) {
	if !filepath.IsLocal(filepath.FromSlash(f.Path)) || f.Old != "" && !filepath.IsLocal(filepath.FromSlash(f.Old)) {
		return nil, fmt.Errorf(lang.T("パスの書き方が違います: %s", "Not a valid path: %s"), f.Path)
	}
	switch {
	case strings.HasSuffix(f.Path, "/"):
		return &Diff{Lines: []string{}, Note: lang.T("新しいフォルダです。中のファイルは「フォルダ」から見てください。", "This is a new folder. Use the Folder button to see its files.")}, nil
	case generatedRe.MatchString(f.Path):
		return &Diff{Lines: []string{}, Note: lang.T("自動で書き換わるファイルなので、行数だけ出します。", "This file is generated, so only its line counts are shown.")}, nil
	}
	if source == FromWork && f.Status == "??" {
		return newFileDiff(filepath.Join(dir, filepath.FromSlash(f.Path)))
	}
	var from, to string
	var err error
	switch source {
	case FromWork:
		from = "HEAD"
		if _, e := git(dir, "rev-parse", "--verify", "-q", "HEAD^{commit}"); e != nil {
			from, err = emptyTree(dir)
		}
	case FromPush:
		to = "HEAD"
		from, err = pushedBase(dir)
	default:
		if base, ok := strings.CutPrefix(source, FromSince); ok {
			to = "HEAD"
			from, err = sinceBase(dir, base)
			break
		}
		if err = checkHash(source); err == nil {
			to = source
			from, err = parentOf(dir, source)
		}
	}
	if err != nil {
		return nil, err
	}
	// 名前の中の * などを、パターンとして読まない
	args := append([]string{"--literal-pathspecs"}, diffArgs(from, to)...)
	args = append(args, "--")
	if f.Old != "" {
		args = append(args, f.Old)
	}
	s, err := gitRaw(dir, append(args, f.Path)...)
	if err != nil {
		return nil, err
	}
	return parseDiff(s), nil
}

func parseDiff(s string) *Diff {
	i := 0
	if !strings.HasPrefix(s, "@@") {
		if i = strings.Index(s, "\n@@"); i < 0 {
			note := lang.T("中身は変わっていません(名前か、実行してよいかどうかだけの変更)。", "The contents are unchanged (only the name or the executable bit changed).")
			if strings.Contains(s, "\nBinary files ") {
				note = lang.T("文字のファイルではないので、中身は出しません。", "This is not a text file, so its contents are not shown.")
			}
			return &Diff{Lines: []string{}, Note: note}
		}
		i++
	}
	return clipLines(strings.Split(strings.TrimSuffix(s[i:], "\n"), "\n"))
}

func clipLines(lines []string) *Diff {
	d := &Diff{Lines: lines}
	if len(lines) > diffLines {
		d.Lines, d.Cut = lines[:diffLines], true
	}
	for i, l := range d.Lines {
		l = strings.TrimSuffix(l, "\r")
		if r := []rune(l); len(r) > diffWidth {
			l = string(r[:diffWidth]) + "…"
		}
		d.Lines[i] = strings.ToValidUTF8(l, "\uFFFD")
	}
	return d
}

// newFileDiff は、まだ Git に入れていないファイルを、全部の行が足されたものとして返す。
func newFileDiff(file string) (*Diff, error) {
	const limit = 1 << 20
	fi, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return &Diff{Lines: []string{}, Note: lang.T("ふつうのファイルではないので、中身は出しません。", "This is not a regular file, so its contents are not shown.")}, nil
	}
	if fi.Size() > limit {
		return &Diff{Lines: []string{}, Note: lang.T("大きいファイルなので、中身は出しません。", "This file is too large to show.")}, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return &Diff{Lines: []string{}, Note: lang.T("空のファイルです。", "This file is empty.")}, nil
	}
	if strings.IndexByte(string(b[:min(len(b), 8000)]), 0) >= 0 {
		return &Diff{Lines: []string{}, Note: lang.T("文字のファイルではないので、中身は出しません。", "This is not a text file, so its contents are not shown.")}, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i := range lines {
		lines[i] = "+" + lines[i]
	}
	return clipLines(lines), nil
}

// Fetch は origin の情報を取り直す(git fetch)。手元のブランチとファイルは変わらない。
func Fetch(dir string) error { return fetch(dir) }

// FetchQuiet は Fetch と同じだが、名前やパスワードを聞く画面を出さず、要るなら失敗させる。
// まとめて取得するときに画面がいくつも出たり、「ブランチ」を開いただけで聞かれたりしないようにするため。
func FetchQuiet(dir string) error {
	return fetch(dir,
		"GCM_INTERACTIVE=never",     // Git Credential Manager(Windows の Git に付いてくるもの)
		"GIT_ASKPASS=",              // 空にすると、core.askPass と SSH_ASKPASS も使われない
		"SSH_ASKPASS_REQUIRE=never", // ssh が自分で出すもの
	)
}

func fetch(dir string, env ...string) (err error) {
	start := time.Now()
	defer func() {
		if err != nil {
			log.Warn("origin を取得できませんでした", "dir", dir, "err", err)
			return
		}
		log.Info("origin を取得しました", "dir", dir, "time", time.Since(start).Round(time.Millisecond))
	}()
	// 取得に失敗しても git は FETCH_HEAD を空にして日時を変えるので、前に取得した時刻が分かるように戻す
	head := filepath.Join(dir, ".git", "FETCH_HEAD")
	if fi, e := os.Stat(head); e == nil {
		if b, e := os.ReadFile(head); e == nil {
			defer func() {
				if err != nil && os.WriteFile(head, b, fi.Mode()) == nil {
					os.Chtimes(head, time.Time{}, fi.ModTime())
				}
			}()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	cmd := gitCommand("-C", dir, "fetch", "--quiet", "origin")
	// 端末が無いので、名前やパスワードを聞かれたら待たずに失敗させる(Windows の資格情報の画面は出る)
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), env...)
	cmd.WaitDelay = time.Second
	var msg strings.Builder
	cmd.Stderr = &msg
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { cmd.Process.Kill() })
	defer stop()
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return errors.New(lang.T("origin からの返事が無いので、取得をやめました", "Fetch canceled: origin did not respond"))
	case err != nil && strings.TrimSpace(msg.String()) != "":
		return fmt.Errorf(lang.T("取得できませんでした: %s", "Fetch failed: %s"), hideSecret(strings.TrimSpace(msg.String())))
	case err != nil:
		return fmt.Errorf(lang.T("取得できませんでした: %w", "Fetch failed: %w"), err)
	}
	return nil
}
