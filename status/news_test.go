package status

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newsOf(t *testing.T, dir, from string) *News {
	t.Helper()
	n, err := NewsOf(dir, from)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// drawNews は版ごとの変更を1行ずつの文字にする。
func drawNews(n *News) (out []string) {
	for _, p := range n.Parts {
		s := strings.Join(p.Tags, "+") + ":"
		for _, c := range p.Changes {
			s += " " + strings.TrimPrefix(c.Kind+"/", "/") + c.Commit.Subject
		}
		out = append(out, s)
	}
	return
}

func wantNews(t *testing.T, n *News, from string, want ...string) {
	t.Helper()
	if got := drawNews(n); n.From != from || !reflect.DeepEqual(got, want) {
		t.Errorf("%s から:\n%s\n期待は %s から:\n%s", n.From, strings.Join(got, "\n"), from, strings.Join(want, "\n"))
	}
}

func tagsOf(n *News) (out []string) {
	for _, x := range n.Tags {
		s := fmt.Sprintf("%s %d", x.Name, x.Commits)
		if x.Apart {
			s += " apart"
		}
		out = append(out, s)
	}
	return
}

func TestNews(t *testing.T) {
	dir := newRepo(t)
	n := newsOf(t, dir, "")
	wantNews(t, n, NewsStart, ": m3 m2 m1") // タグが無ければ、はじめから
	if len(n.Files) != 1 || n.Files[0].Status != "A" {
		t.Errorf("はじめからの差: %+v", n.Files)
	}

	gitAt(t, dir, 1, "tag", "v1")
	commit(t, dir, 1, "b.txt", "b\n")
	commits(t, dir, "feat: x", "fix(ui)!: y", "perf: z", "feature: w")
	gitAt(t, dir, 0, "tag", "-a", "-m", "二つ目", "v2")
	gitAt(t, dir, 0, "tag", "same")
	n = newsOf(t, dir, "")
	wantNews(t, n, "v1", ":", "v2+same: feature: w perf/z fix/ui: y feat/x b.txt") // 一番新しいタグには変更が無い
	if got := tagsOf(n); !reflect.DeepEqual(got, []string{"v2 0", "same 0", "v1 5"}) {
		t.Errorf("タグ: %q", got)
	}
	if n.Parts[0].Time != nil || n.Parts[1].Time == nil || n.Branch != "main" {
		t.Errorf("版: %+v", n)
	}
	commits(t, dir, "fix: next")
	wantNews(t, newsOf(t, dir, ""), "v2", ": fix/next")
	wantNews(t, newsOf(t, dir, "v1"), "v1", ": fix/next", "v2+same: feature: w perf/z fix/ui: y feat/x b.txt")
	wantNews(t, newsOf(t, dir, NewsStart), NewsStart, ": fix/next", "v2+same: feature: w perf/z fix/ui: y feat/x b.txt", "v1: m3 m2 m1")

	// 差は、選んだタグから HEAD まで
	n = newsOf(t, dir, "v1")
	if len(n.Files) != 1 || n.Files[0].Path != "b.txt" {
		t.Fatalf("差のファイル: %+v", n.Files)
	}
	d, err := FileDiff(dir, n.Source, n.Files[0])
	if err != nil || len(d.Lines) != 2 || d.Lines[1] != "+b" {
		t.Errorf("差: %+v %v", d, err)
	}
	if d, err = FileDiff(dir, FromSince, File{Path: "a.txt"}); err != nil || len(d.Lines) != 4 {
		t.Errorf("はじめからの差: %+v %v", d, err)
	}

	for _, x := range []string{"v3", "main", "--all", "v1^"} { // タグの名前だけを受け取る
		if _, err := NewsOf(dir, x); err == nil {
			t.Errorf("%q を断らない", x)
		}
	}
	if _, err := FileDiff(dir, FromSince+"--all", File{Path: "a.txt"}); err == nil {
		t.Error("ハッシュでないものを断らない")
	}
}

// main に付けたタグは、作業しているブランチからはたどれない。
func TestNewsApart(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	release := func(days int, tag string) {
		gitAt(t, dir, days, "switch", "-q", "main")
		gitAt(t, dir, days, "merge", "-q", "--no-ff", "-m", "merge "+tag, "features")
		gitAt(t, dir, days, "tag", tag)
		gitAt(t, dir, days, "switch", "-q", "features")
	}
	commits(t, dir, "feat: a")
	release(9, "v1")
	commits(t, dir, "feat: b")
	release(8, "v2")
	n := newsOf(t, dir, "")
	wantNews(t, n, "v1", ":", "v2: feat/b")
	if got := tagsOf(n); !reflect.DeepEqual(got, []string{"v2 0 apart", "v1 1 apart"}) || len(n.Only) != 0 { // マージのコミットは数えない
		t.Errorf("タグ: %q %+v", got, n.Only)
	}

	// main だけで直した版
	gitAt(t, dir, 7, "switch", "-q", "main")
	commits(t, dir, "fix: hot")
	gitAt(t, dir, 7, "tag", "v2.1")
	gitAt(t, dir, 7, "switch", "-q", "features")
	commits(t, dir, "feat: c")
	n = newsOf(t, dir, "")
	wantNews(t, n, "v2.1", ": feat/c")
	if len(n.Only) != 1 || n.Only[0].Commit.Subject != "hot" {
		t.Errorf("タグにだけあるもの: %+v", n.Only)
	}
}

func TestNewsBody(t *testing.T) {
	for _, x := range [][2]string{
		{"", ""},
		{"本文\r\n二行目\r\n\r\nいつもの一言\r\n\r\nCo-Authored-By: a <a@example.com>\r\n", "本文\n二行目"},
		{"いつもの一言", ""},
		{"理由\n\nNote: これは本文", "理由\n\nNote: これは本文"},
		{"理由\n\nSigned-off-by: a\n続き", "理由\n\nSigned-off-by: a\n続き"},
		{"Signed-off-by: a\nReviewed-by: b", ""},
	} {
		if got := trimBody(x[0], "いつもの一言"); got != x[1] {
			t.Errorf("%q → %q、期待は %q", x[0], got, x[1])
		}
	}

	dir := newRepo(t)
	for i := range 4 {
		gitAt(t, dir, 1, "commit", "-q", "--allow-empty", "-m", fmt.Sprintf("c%d", i), "-m", fmt.Sprintf("理由 %d", i), "-m", "いつもの一言", "-m", "Co-Authored-By: a <a@example.com>")
	}
	gitAt(t, dir, 1, "commit", "-q", "--allow-empty", "-m", "c4", "-m", "ほかの文")
	c := newsOf(t, dir, "").Parts[0].Changes
	if c[0].Body != "ほかの文" || c[1].Body != "理由 3" {
		t.Errorf("本文: %+v", c[:2])
	}
}

func TestNewsEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	initRepo(t, dir)
	if _, err := NewsOf(dir, ""); err == nil {
		t.Error("コミットの無いリポジトリで失敗しない")
	}
}
