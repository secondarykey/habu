package status

// 取り込み済みのブランチ。消してよいかどうかを、画面と AI が見て決められるようにする。画面からは、消してよいものだけを消せる。

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/secondarykey/habu/lang"
)

// MergedBranch は、取り込み前のコミットを持たない手元のブランチ。今のブランチと、手元の main(origin の既定のブランチと同じ名前)は入れない。
type MergedBranch struct {
	Name string `json:"name"`
	Safe bool   `json:"safe"` // 消してよい。既定のブランチに全部入っていて、使っている所も無く、git branch -d で消せる
	Last Commit `json:"last"`

	In    string `json:"in"`    // コミットが入っているブランチ。origin の既定のブランチ、手元の main、今のブランチの順に、先に見つかったもの
	Same  bool   `json:"same"`  // In と同じコミットにある
	NotIn string `json:"notIn"` // In には入っているが、まだ入っていない既定のブランチ。無ければ空

	Commits int `json:"commits"` // どこにも入っていないコミットの数。変更は、別のコミットとして In にある
	Merges  int `json:"merges"`  // そのうちのマージの数。マージで直した分があるかまでは見ない

	Refused         string `json:"refused"`         // git branch -d が断る理由になる、このブランチがまだ入っていないブランチ。断らなければ空
	Worktree        string `json:"worktree"`        // このブランチを使っている worktree のフォルダ。使っている間は消せない
	WorktreeMissing bool   `json:"worktreeMissing"` // その worktree のフォルダはもう無い(git worktree prune のあとなら消せる)

	tip string // Last の省略しないハッシュ
}

// localBranch は手元のブランチ1つ。
type localBranch struct {
	name, tip, upstream string
	current             bool // 今のブランチ
	last                Commit
}

// localBranches は手元のブランチを、新しい順に返す。
func localBranches(dir string) ([]localBranch, error) {
	s, err := gitRaw(dir, "for-each-ref", "--sort=-committerdate",
		"--format=%(HEAD)%(refname:lstrip=2)%00%(objectname)%00%(upstream)%00%(objectname:short)%00%(committerdate:unix)%00%(subject)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var out []localBranch
	for _, l := range strings.Split(s, "\n") {
		if f := strings.SplitN(l, "\x00", 4); len(f) == 4 {
			out = append(out, localBranch{f[0][1:], f[1], f[2], f[0][0] == '*', parseCommit(f[3])})
		}
	}
	return out, nil
}

// holder は、ほかのブランチが入っているかどうかを見る相手。
type holder struct {
	name, tip string
	merged    map[string]bool // 入っている手元のブランチ
}

func holderOf(dir, name, tip string) (*holder, error) {
	h := &holder{name, tip, map[string]bool{}}
	s, err := gitRaw(dir, "for-each-ref", "--merged="+tip, "--format=%(refname:lstrip=2)", "refs/heads")
	for _, b := range strings.Fields(s) {
		h.merged[b] = true
	}
	return h, err
}

// mergedInto は b がどこに入っているかを調べる。defaults は既定のブランチ(origin のもの、手元のものの順)、head は今のブランチ。
func (b localBranch) mergedInto(dir string, defaults []*holder, head *holder) (MergedBranch, error) {
	m := MergedBranch{Name: b.name, Last: b.last, tip: b.tip}
	for _, h := range append(defaults[:len(defaults):len(defaults)], head) {
		if h.merged[b.name] {
			m.In, m.Same = h.name, h.tip == b.tip
			break
		}
	}
	if len(defaults) > 0 && m.In != defaults[0].name && m.In != "" {
		m.NotIn = defaults[0].name
	}
	if m.In == "" { // 変更だけが、別のコミットとして入っている
		m.In = head.name
		args := []string{b.tip, "--not", head.tip}
		for _, h := range defaults {
			args = append(args, h.tip)
		}
		var err error
		if m.Commits, err = countCommits(dir, args...); err != nil {
			return m, err
		}
		if m.Merges, err = countCommits(dir, append([]string{"--merges"}, args...)...); err != nil {
			return m, err
		}
	}
	// git branch -d は、追跡しているブランチがあればそれと、無ければ今のブランチと比べる
	if up := b.upstream; up != "" && refExists(dir, up) {
		if _, err := git(dir, "merge-base", "--is-ancestor", b.tip, up); err != nil {
			m.Refused = strings.TrimPrefix(strings.TrimPrefix(up, "refs/heads/"), "refs/remotes/")
		}
	} else if !head.merged[b.name] {
		m.Refused = head.name
	}
	settled := len(defaults) == 0 // 既定のブランチが分からなければ、今のブランチに入っていればよい
	for _, h := range defaults {
		settled = settled || h.name == m.In
	}
	m.Safe = settled && m.Commits == 0 && m.Refused == ""
	return m, nil
}

// markWorktrees は、worktree で使っているブランチに印を付ける。
func (g *GitStatus) markWorktrees() {
	for i := range g.Merged {
		m := &g.Merged[i]
		for _, w := range g.Worktrees {
			if w.Branch == m.Name {
				m.Worktree, m.WorktreeMissing, m.Safe = filepath.Base(w.Path), w.Missing, false
			}
		}
	}
}

// DeleteBranch は手元のブランチ name を消し、それがあったコミットの省略しないハッシュを返す。origin のブランチには触らない。
// 画面に出したあとで変わっているかもしれないので、消す直前に調べ直し、消してよいものでなければ消さない。
func DeleteBranch(dir, name string) (string, error) {
	g := &GitStatus{}
	if err := g.scanOthers(dir, func(time.Time) {}); err != nil {
		return "", err
	}
	i := slices.IndexFunc(g.Merged, func(m MergedBranch) bool { return m.Name == name && m.Safe })
	if i < 0 {
		return "", fmt.Errorf(lang.T("%s は、今は「消してよい」ではないので、消しませんでした", "%s was not deleted because it is no longer safe to delete"), name)
	}
	// 調べてから消すまでに変わっても、git がもう一度確かめて断るように、-D や update-ref は使わない
	if _, err := gitRaw(dir, "branch", "-d", "--", name); err != nil {
		return "", err
	}
	return g.Merged[i].tip, nil
}
