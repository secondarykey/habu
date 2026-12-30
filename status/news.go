package status

// タグから今までに入った変更。前の版から何が変わったかを、リリースノートのように読むためのもの。
//
// タグが今のブランチからたどれなくてもよい。「今のブランチにあって、そのタグに無いコミット」を出す
// (リリースのタグを main に付けて、別のブランチで作業を続けていると、いつもこうなる)。

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/secondarykey/habu/lang"
)

const (
	NewsStart = "*" // NewsOf の from。タグではなく、はじめから。* はタグの名前に使えない

	newsMax  = 1000 // 出すコミットの数の上限
	newsTags = 200  // 選べるタグの数の上限
)

// News は From から今までに入った変更。
type News struct {
	Branch string       `json:"branch"` // ブランチに居なければ空
	From   string       `json:"from"`   // タグの名前か NewsStart
	Source string       `json:"source"` // Files の差を取るときに FileDiff に渡すもの
	Tags   []NewsTag    `json:"tags"`   // 選べるタグ。新しい順
	Parts  []NewsPart   `json:"parts"`  // 版ごとの変更。新しい順で、先頭はまだどのタグにも無いもの
	Only   []NewsCommit `json:"only"`   // From にだけあって、今のブランチに無いコミット
	Files  []File       `json:"files"`  // From と今との、ファイルの差
	Cut    bool         `json:"cut"`    // 多いので、新しいほうから newsMax 個までにした
}

// NewsTag はタグ1つ。
type NewsTag struct {
	Name    string    `json:"name"`
	Time    time.Time `json:"time"`
	Commits int       `json:"commits"` // 今のブランチにあって、このタグに無いコミットの数。マージは数えない
	Apart   bool      `json:"apart"`   // 今のブランチからたどれない
}

// NewsPart は1つの版で入った変更。
type NewsPart struct {
	Tags    []string     `json:"tags"` // 同じコミットに付いたタグは、まとめて1つ。空ならまだどのタグにも無いもの
	Time    *time.Time   `json:"time"` // タグを付けた時刻。Tags が空なら null
	Changes []NewsCommit `json:"changes"`
}

// NewsCommit はコミット1つ。
type NewsCommit struct {
	Commit Commit `json:"commit"` // Kind があるとき、件名から feat: などを除く
	Kind   string `json:"kind"`   // feat / fix / perf。ほかは空
	Body   string `json:"body"`   // 件名を除いた本文。Co-Authored-By: などと、どのコミットにも付ける決まり文句は除く
}

// newsTag は、コミットに付いたタグ。
type newsTag struct {
	name, hash string
	time       time.Time
}

// NewsOf は dir の、from から今までに入った変更を返す。from はタグの名前か NewsStart。
// 空なら、今までに変更のある一番新しいタグ(どのタグにも無ければ一番新しいもの、タグが無ければ NewsStart)。
func NewsOf(dir, from string) (*News, error) {
	if !refExists(dir, "HEAD") {
		return nil, errors.New(lang.T("まだコミットがありません", "No commits yet"))
	}
	tags, err := commitTags(dir)
	if err != nil {
		return nil, err
	}
	t, err := readTree(dir, tags)
	if err != nil {
		return nil, err
	}
	n := &News{From: from, Tags: []NewsTag{}, Parts: []NewsPart{}, Only: []NewsCommit{}}
	n.Branch, _ = git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	now := t.reach(t.head)
	in := map[string][]bool{} // タグのコミットから、たどれるもの
	for _, x := range tags {
		if in[x.hash] == nil {
			in[x.hash] = t.reach(t.index[x.hash])
		}
	}
	tags = t.sortTags(tags, in)
	for _, x := range tags {
		n.Tags = append(n.Tags, NewsTag{Name: x.name, Time: x.time, Commits: t.count(now, in[x.hash]), Apart: !now[t.index[x.hash]]})
	}
	if n.From == "" {
		n.From = NewsStart
		if len(tags) > 0 {
			n.From = tags[0].name
		}
		for _, x := range n.Tags {
			if x.Commits > 0 {
				n.From = x.Name
				break
			}
		}
	}
	base, old := "", make([]bool, len(t.parents)) // 比べるコミットと、そこまでに入っているもの
	if n.From != NewsStart {
		for _, x := range tags {
			if x.name == n.From {
				base = x.hash
			}
		}
		if base == "" {
			return nil, fmt.Errorf(lang.T("タグが見つかりません: %s", "Tag not found: %s"), n.From)
		}
		old = in[base]
	}
	n.Source = FromSince + base

	var changes []NewsCommit
	var hashes []string
	jobs := []func() error{
		func() (err error) {
			args := []string{"HEAD"}
			if base != "" {
				args = append(args, "^"+base)
			}
			changes, hashes, err = newsLog(dir, append([]string{"-n", strconv.Itoa(newsMax + 1)}, args...)...)
			return
		},
		func() (err error) {
			n.Files, err = sinceFiles(dir, base)
			return
		},
	}
	if base != "" && t.count(old, now) > 0 {
		jobs = append(jobs, func() (err error) {
			n.Only, _, err = newsLog(dir, "-n", strconv.Itoa(newsMax), base, "^HEAD")
			return
		})
	}
	var closing string
	jobs = append(jobs, func() (err error) {
		closing, err = closingOf(dir)
		return
	})
	if err := together(jobs...); err != nil {
		return nil, err
	}
	if len(changes) > newsMax {
		changes, n.Cut = changes[:newsMax], true
	}
	for _, list := range [][]NewsCommit{changes, n.Only} {
		for i := range list {
			list[i].Body = trimBody(list[i].Body, closing)
		}
	}

	// 古いタグから順に、まだどのタグにも入れていないものを、その版で入ったものとする
	part := make([]int, len(t.parents)) // コミットが、parts の何番目に入るか
	parts := []NewsPart{{Tags: []string{}, Changes: []NewsCommit{}}}
	seen := map[string]int{}
	for i := len(tags) - 1; i >= 0; i-- {
		x := tags[i]
		at := t.index[x.hash]
		if old[at] {
			continue
		}
		if k, ok := seen[x.hash]; ok {
			parts[k].Tags = append([]string{x.name}, parts[k].Tags...)
			continue
		}
		seen[x.hash] = len(parts)
		for c, ok := range in[x.hash] {
			if ok && !old[c] && part[c] == 0 {
				part[c] = len(parts)
			}
		}
		parts = append(parts, NewsPart{Tags: []string{x.name}, Time: &x.time, Changes: []NewsCommit{}})
	}
	for i, c := range changes {
		p := &parts[part[t.index[hashes[i]]]]
		p.Changes = append(p.Changes, c)
	}
	n.Parts = append(n.Parts, parts[0])
	for i := len(parts) - 1; i > 0; i-- {
		if len(parts[i].Changes) > 0 {
			n.Parts = append(n.Parts, parts[i])
		}
	}
	return n, nil
}

// commitTags はコミットに付いたタグを、新しいほうから newsTags 個。
func commitTags(dir string) (out []newsTag, err error) {
	s, err := gitRaw(dir, "for-each-ref", "--sort=-version:refname", "--sort=-creatordate",
		"--format=%(refname)%09%(creatordate:unix)%09%(objecttype)%09%(objectname)%09%(*objecttype)%09%(*objectname)", "refs/tags")
	if err != nil {
		return nil, err
	}
	for _, l := range strings.Split(s, "\n") {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(f) != 6 || len(out) == newsTags {
			continue
		}
		if f[2] == "tag" { // 注釈付きのタグ
			f[2], f[3] = f[4], f[5]
		}
		if f[2] != "commit" {
			continue
		}
		sec, _ := strconv.ParseInt(f[1], 10, 64)
		out = append(out, newsTag{strings.TrimPrefix(f[0], "refs/tags/"), f[3], time.Unix(sec, 0)})
	}
	return out, nil
}

// tree はコミットのつながり。タグの数だけ git を動かすと遅いので、一度に読んで、ここでたどる。
type tree struct {
	index   map[string]int
	parents [][]int
	head    int
}

func readTree(dir string, tags []newsTag) (*tree, error) {
	args := []string{"rev-list", "--parents", "HEAD"}
	for _, x := range tags {
		args = append(args, x.hash)
	}
	s, err := gitRaw(dir, args...)
	if err != nil {
		return nil, err
	}
	head, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	t := &tree{index: map[string]int{}}
	at := func(h string) int {
		i, ok := t.index[h]
		if !ok {
			i = len(t.parents)
			t.index[h] = i
			t.parents = append(t.parents, nil)
		}
		return i
	}
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		c := at(f[0])
		for _, p := range f[1:] {
			i := at(p) // t.parents が作り直されることがあるので、先に決める
			t.parents[c] = append(t.parents[c], i)
		}
	}
	t.head = at(head)
	return t, nil
}

// reach は、コミット from からたどれるもの(from も含む)。
func (t *tree) reach(from int) []bool {
	in := make([]bool, len(t.parents))
	in[from] = true
	for next := []int{from}; len(next) > 0; {
		c := next[len(next)-1]
		next = next[:len(next)-1]
		for _, p := range t.parents[c] {
			if !in[p] {
				in[p] = true
				next = append(next, p)
			}
		}
	}
	return in
}

// sortTags は新しい順の tags を、たどれるもの(前の版)が必ず後ろに来るように並べ直す。
// タグの時刻はコミットの時刻のことが多く、続けてコミットすると同じになるので、時刻だけでは前後が決まらない。
func (t *tree) sortTags(tags []newsTag, in map[string][]bool) []newsTag {
	out := make([]newsTag, 0, len(tags)) // 古い順
	done := make([]bool, len(tags))
	var add func(i int)
	add = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		for k := len(tags) - 1; k >= 0; k-- {
			if tags[k].hash != tags[i].hash && in[tags[i].hash][t.index[tags[k].hash]] {
				add(k)
			}
		}
		out = append(out, tags[i])
	}
	for i := len(tags) - 1; i >= 0; i-- {
		add(i)
	}
	slices.Reverse(out)
	return out
}

// count は in にあって out に無いコミットの数。マージは数えない。
func (t *tree) count(in, out []bool) (n int) {
	for i, p := range t.parents {
		if in[i] && !out[i] && len(p) < 2 {
			n++
		}
	}
	return
}

var kindRe = regexp.MustCompile(`^(?i:(feat|fix|perf))(?:\(([^)]*)\))?!?:\s*(\S.*)$`)

// newsLog は args のコミットを、マージを除いて新しい順に返す。hashes は省略しないハッシュ。
func newsLog(dir string, args ...string) (out []NewsCommit, hashes []string, err error) {
	args = append([]string{"log", "--no-merges", "--format=%H%x00%h%x00%ct%x00%s%x00%b%x00"}, args...)
	s, err := gitRaw(dir, append(args, "--")...)
	if err != nil {
		return nil, nil, err
	}
	out = []NewsCommit{}
	f := strings.Split(s, "\x00")
	for ; len(f) > 5; f = f[5:] {
		c := NewsCommit{Commit: parseCommit(strings.Join(f[1:4], "\x00")), Body: f[4]}
		if m := kindRe.FindStringSubmatch(c.Commit.Subject); m != nil {
			c.Kind, c.Commit.Subject = strings.ToLower(m[1]), m[3]
			if m[2] != "" {
				c.Commit.Subject = m[2] + ": " + m[3]
			}
		}
		out = append(out, c)
		hashes = append(hashes, strings.TrimSpace(f[0]))
	}
	return out, hashes, nil
}

// Co-Authored-By: のように、- でつないだ名前で始まる行だけの段落
var trailerRe = regexp.MustCompile(`^[A-Za-z]+(-[A-Za-z]+)+: \S`)

// lastPart は本文を、最後の段落とその前とに分ける。
func lastPart(s string) (rest, last string) {
	if i := strings.LastIndex(s, "\n\n"); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i:])
	}
	return "", s
}

// trimBody は本文の終わりから、Co-Authored-By: などと、決まり文句 closing を除く。
func trimBody(s, closing string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	for s != "" {
		rest, last := lastPart(s)
		if last != closing {
			for _, l := range strings.Split(last, "\n") {
				if !trailerRe.MatchString(l) {
					return s
				}
			}
		}
		s = rest
	}
	return s
}

// closingOf は、コミットの最後にいつも書いてある1行(署名の類い)。無ければ空。
// 新しい 50 個のうち、本文のあるものの半分より多く(3 個以上)で同じなら、そうみなす。
func closingOf(dir string) (string, error) {
	list, _, err := newsLog(dir, "-n", "50", "HEAD")
	if err != nil {
		return "", err
	}
	count, all := map[string]int{}, 0
	for _, c := range list {
		if _, last := lastPart(trimBody(c.Body, "")); last != "" {
			all++
			if !strings.Contains(last, "\n") {
				count[last]++
			}
		}
	}
	for s, n := range count {
		if n >= 3 && n*2 > all {
			return s, nil
		}
	}
	return "", nil
}

// FromSince は FileDiff の source。後ろのコミットから HEAD まで。後ろが空なら、はじめから。
const FromSince = "since:"

func sinceBase(dir, base string) (string, error) {
	if base == "" {
		return emptyTree(dir)
	}
	return base, checkHash(base)
}

func sinceFiles(dir, base string) ([]File, error) {
	from, err := sinceBase(dir, base)
	if err != nil {
		return nil, err
	}
	return diffFiles(dir, from, "HEAD")
}
