package status

// 画面で開いているアプリの、押した欄だけの調べ直し。

import (
	"fmt"
	"time"

	"github.com/secondarykey/habu/lang"
)

// Part は画面の欄。
type Part string

const (
	PartOrigin   Part = "origin"   // origin との差。グラフに出すので、ほかのブランチと worktree も調べ直す
	PartGraph    Part = "graph"    // グラフの絵だけ。ほかの欄は前に調べたまま
	PartWork     Part = "work"     // 未コミット
	PartBranches Part = "branches" // ほかのブランチと worktree
	PartSetup    Part = "setup"    // 版とビルド
	PartTodos    Part = "todos"    // TODO.md
)

// UpdatePart は s のアプリの part だけを調べ直す。Detail の、調べなかった欄は nil。s は変えない。dirs は Rescan と同じ。
// フォルダが無くなったなど、前と違いすぎるときは、NewDetail と同じく全部を調べ直す。
func UpdatePart(s *AppStatus, part Part, dirs []string) (*Detail, error) {
	if !isDir(s.Dir) || isRepo(s.Dir) != (s.Git != nil) {
		return NewDetail(s, dirs)
	}
	now := time.Now()
	out := *s
	touch := func(t time.Time) {
		if out.LastActivity == nil || t.After(*out.LastActivity) {
			t = t.Local()
			out.LastActivity = &t
		}
	}
	d := &Detail{App: &out}
	a := &App{Name: s.Name, Dir: s.Dir}
	a.Git = s.Git != nil
	switch part {
	case PartTodos:
		a.markNested(dirs)
		a.scanTodos()
		out.Todos = todosOf(a)
	case PartSetup:
		a.markNested(dirs)
		a.scanAgents()
		a.scanSetup()
		out.Tech, out.Setup, out.Agents = a.Tech, a.Setup, a.Agents
	case PartGraph, PartWork, PartBranches, PartOrigin:
		if s.Git == nil {
			break
		}
		g := *s.Git
		var err error
		switch part {
		case PartGraph:
			err = d.scanGraph(s.Dir, &g)
		case PartWork:
			if g.Changes, err = changesOf(s.Dir, touch); err == nil {
				d.Work, err = workFiles(s.Dir, &g)
			}
		case PartBranches:
			err = g.scanOthers(s.Dir, touch)
		case PartOrigin:
			a.GitInfo = gitRemote(s.Dir)
			var next *GitStatus
			if next, err = gitStatus(a, g.Changes, touch); err == nil {
				g = *next
				err = together(func() error { return d.scanGraph(s.Dir, &g) }, func() error { return d.scanPush(s.Dir, &g) })
			}
		}
		if err != nil {
			return nil, err
		}
		out.Git = &g
	default:
		return nil, fmt.Errorf(lang.T("知らない欄です: %s", "Unknown section: %s"), part)
	}
	out.Group = out.group(now)
	return d, nil
}
