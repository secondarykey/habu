package status

// 手元の main(origin の既定のブランチと同じ名前のもの)の遅れ。
// ほかのブランチで作業していると、origin/main だけが進み、手元の main は古いまま残る。画面で気付けて、その場で進められるようにする。

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/secondarykey/habu/lang"
)

// MainBranch は、origin の既定のブランチより古い、手元の同じ名前のブランチ。
type MainBranch struct {
	Name     string `json:"name"`
	Upstream string `json:"upstream"` // origin の既定のブランチ
	Behind   int    `json:"behind"`   // Upstream にあって、手元に無いコミットの数
	Ahead    int    `json:"ahead"`    // 手元にあって、Upstream に無いコミットの数

	Current         bool   `json:"current"`  // 今のブランチ
	Worktree        string `json:"worktree"` // このブランチを使っている worktree のフォルダ
	WorktreeMissing bool   `json:"worktreeMissing"`

	Movable bool `json:"movable"` // 作業中のファイルを変えずに、Upstream まで進められる
}

// scanMain は g.Main を調べる。g.Branch と g.Worktrees を先に調べておくこと。
func (g *GitStatus) scanMain(dir string) error {
	g.Main = nil
	base := defaultBranch(dir)
	if base == "" {
		return nil
	}
	m := &MainBranch{Name: strings.TrimPrefix(base, "origin/"), Upstream: base}
	if !refExists(dir, "refs/heads/"+m.Name) {
		return nil
	}
	s, err := gitRaw(dir, "rev-list", "--left-right", "--count", "refs/remotes/"+base+"...refs/heads/"+m.Name)
	if err != nil {
		return err
	}
	if _, err := fmt.Sscan(s, &m.Behind, &m.Ahead); err != nil {
		return err
	}
	if m.Behind == 0 {
		return nil
	}
	m.Current = g.Branch == m.Name
	for _, w := range g.Worktrees {
		if w.Branch == m.Name {
			m.Worktree, m.WorktreeMissing = filepath.Base(w.Path), w.Missing
		}
	}
	m.Movable = m.Ahead == 0 && !m.Current && m.Worktree == ""
	g.Main = m
	return nil
}

// UpdateMain は手元の main を、origin の既定のブランチの、最後に取得した所まで進める。今のブランチとファイルには触らず、origin からの取得もしない。
// 画面に出したあとで変わっているかもしれないので、進める直前に調べ直し、進めてよいものでなければ進めない。
// 返すのは、進めたもの(もう追い付いていれば nil)と、それまであったコミットの省略しないハッシュ。
func UpdateMain(dir string) (*MainBranch, string, error) {
	g := &GitStatus{}
	g.Branch, _ = git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if err := g.scanWorktrees(dir, func(time.Time) {}); err != nil {
		return nil, "", err
	}
	if err := g.scanMain(dir); err != nil {
		return nil, "", err
	}
	m := g.Main
	if m == nil {
		return nil, "", nil
	}
	if !m.Movable {
		return nil, "", fmt.Errorf(lang.T("%s は、今は進められないので、そのままにしました", "%s was left as it is because it can't be updated now"), m.Name)
	}
	from, err := commitOf(dir, "refs/heads/"+m.Name)
	if err != nil {
		return nil, "", err
	}
	// 調べてから進めるまでに変わっても、git がもう一度確かめて断るように、branch -f や update-ref は使わない。
	// FETCH_HEAD は、origin から取得した時刻(GitStatus.FetchedAt)に使っているので、書かせない
	_, err = gitRaw(dir, "fetch", "--quiet", "--no-write-fetch-head", "--no-tags", "--no-prune", "--no-recurse-submodules",
		".", "refs/remotes/"+m.Upstream+":refs/heads/"+m.Name)
	return m, from, err
}
