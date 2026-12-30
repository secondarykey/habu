package status

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// draw はグラフを1行ずつの文字にする。0<1.3 は、この線の 0 番目の点が、1 番目の線の 3 番目の点から分かれた(> は取り込まれた)こと。
// [+3] はまとめた点、* は origin に無い点。
func draw(g *Graph) (out []string) {
	for _, l := range g.Lanes {
		s := l.Kind + " " + l.Name
		for _, x := range l.Links {
			arrow := "<"
			if x.Into {
				arrow = ">"
			}
			s += fmt.Sprintf(" %d%s%d.%d", x.Node, arrow, x.Lane, x.To)
		}
		s += ":"
		for _, n := range l.Nodes {
			x := ""
			if n.Fold {
				x = fmt.Sprintf("[+%d]", n.Commits)
			} else {
				x = n.Commit.Subject
				if n.Commits > 1 {
					x += fmt.Sprintf("(%d)", n.Commits)
				}
			}
			if n.Local {
				x += "*"
			}
			if len(n.Refs) > 0 {
				x += "{" + strings.Join(n.Refs, " ") + "}"
			}
			s += " " + x
		}
		out = append(out, s)
	}
	return
}

func commits(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		gitAt(t, dir, 1, "commit", "-q", "--allow-empty", "-m", n)
	}
}

// origin のあるリポジトリ。main に m1〜m3 があり、push 済み。
func newRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	origin, dir := filepath.Join(base, "origin.git"), filepath.Join(base, "app")
	gitAt(t, base, 1, "init", "-q", "--bare", "-b", "main", origin)
	gitAt(t, base, 1, "init", "-q", "-b", "main", dir)
	gitAt(t, dir, 1, "config", "core.autocrlf", "false")
	write(t, filepath.Join(dir, "a.txt"), "1\n2\n3\n")
	gitAt(t, dir, 1, "add", ".")
	commits(t, dir, "m1", "m2", "m3")
	gitAt(t, dir, 1, "remote", "add", "origin", origin)
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	return dir
}

func detail(t *testing.T, dir string) *Detail {
	t.Helper()
	d, err := NewDetail(&AppStatus{Name: "app", Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.App.Error != "" {
		t.Fatal(d.App.Error)
	}
	if err := d.scanGraph(dir, d.App.Git); err != nil {
		t.Fatal(err)
	}
	return d
}

func wantGraph(t *testing.T, d *Detail, want ...string) {
	t.Helper()
	if got := draw(d.Graph); !reflect.DeepEqual(got, want) {
		t.Errorf("グラフ:\n%s\nほしいもの:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// 今のブランチの、origin に無い点の合計は、未push の数と同じ
	n := 0
	for _, l := range d.Graph.Lanes {
		for _, x := range l.Nodes {
			if l.Kind == "head" && x.Local {
				n += x.Commits
			}
		}
	}
	if u := d.App.Git.Unpushed; u != nil && *u != n {
		t.Errorf("グラフの合計 %d、未push %d", n, *u)
	}
}

func TestGraph(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "tag", "v1")
	wantGraph(t, detail(t, dir), "origin origin/main: m1 m2 m3{main origin/main v1}")

	// push していないコミット。取り込んだコミットはマージの点に数え、消していないブランチは線を残す
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1", "f2", "f3")
	gitAt(t, dir, 1, "switch", "-q", "-c", "side")
	commits(t, dir, "s1", "s2")
	gitAt(t, dir, 1, "switch", "-q", "features")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge", "side")
	commits(t, dir, "f4", "f5", "f6")
	wantGraph(t, detail(t, dir),
		"origin origin/main: m1 m2 m3{origin/main main v1}",
		"head features 0<0.2: [+2]* f3* merge(3)* f4* f5* f6*",
		"merged side 0<1.1 1>1.2: s1* s2*")

	// 取り込んでいないブランチと、どのブランチにも無い worktree のコミット
	gitAt(t, dir, 1, "switch", "-q", "-c", "claude/x", "HEAD~2")
	write(t, filepath.Join(dir, "x.txt"), "x\n")
	gitAt(t, dir, 1, "add", ".")
	commits(t, dir, "x1")
	gitAt(t, dir, 1, "switch", "-q", "features")
	tree := filepath.Join(filepath.Dir(dir), "tree")
	gitAt(t, dir, 1, "worktree", "add", "-q", "--detach", tree, "main")
	commits(t, tree, "w1", "w2", "w3", "w4", "w5")
	wantGraph(t, detail(t, dir),
		"origin origin/main: m1 m2 m3{origin/main main v1}",
		"head features 0<0.2: [+2]* f3* merge(3)* f4* f5* f6*",
		"branch claude/x 0<1.3: x1*",
		"merged side 0<1.1 1>1.2: s1* s2*",
		"worktree tree 0<0.2: [+2]* w3* w4* w5*")
}

// GitHub で PR をマージすると、origin/main だけにマージのコミットができる。
func TestGraphOriginAhead(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1")
	gitAt(t, dir, 1, "push", "-q", "-u", "origin", "features")
	gitAt(t, dir, 1, "switch", "-q", "--detach", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "PR", "features")
	gitAt(t, dir, 1, "push", "-q", "origin", "HEAD:main")
	gitAt(t, dir, 1, "switch", "-q", "features")
	commits(t, dir, "f2")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.3: PR{origin/main}",
		"head features: m1 m2 m3{main} f1{origin/features} f2*")
}

// main とそのタグが、枝が分かれているあいだも、マージで取り込んだあとも出ること
func TestGraphTags(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	gitAt(t, dir, 3, "commit", "-q", "--allow-empty", "-m", "f1")
	gitAt(t, dir, 1, "tag", "v1")
	commits(t, dir, "f2")
	gitAt(t, dir, 1, "push", "-q", "-u", "origin", "features")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 2, "merge", "-q", "--no-ff", "-m", "PR", "features")
	gitAt(t, dir, 1, "tag", "v2")
	gitAt(t, dir, 1, "tag", "starter-v1")
	commits(t, dir, "p1", "p2", "p3", "p4", "p5")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	gitAt(t, dir, 1, "switch", "-q", "features")
	commits(t, dir, "f3")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.3: PR{v2 starter-v1} [+2] p3 p4 p5{origin/main main}",
		"head features: m2 m3 f1{v1} f2{origin/features} f3*")

	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge main", "main")
	commits(t, dir, "f4", "f5", "f6", "f7", "f8")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.1 4>1.3: PR{v2 starter-v1} [+2] p3 p4 p5{origin/main main}",
		"head features: f1{v1} f2{origin/features} f3* merge main* f4* f5* f6* f7* f8*")

	// 取り込んだあとに main が進んでも、取り込んだ分とそのタグは同じ main の線の上に出る
	gitAt(t, dir, 1, "switch", "-q", "-c", "next")
	commits(t, dir, "n1")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "switch", "-q", "-c", "hotfix")
	commits(t, dir, "h1")
	gitAt(t, dir, 1, "tag", "v3")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge hotfix", "hotfix")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	gitAt(t, dir, 1, "switch", "-q", "next")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.1 3>1.3: PR{v2 starter-v1} [+3] p4 p5 merge hotfix(2){origin/main main}",
		"head next: f1{v1} f2 f3* merge main* [+2]* f6* f7* f8*{features} n1*",
		"merged hotfix 0<0.3 0>0.4: h1{v3}")

	// main が今のブランチを取り込んだ所も、線でつなぐ
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "PR2", "next")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	gitAt(t, dir, 1, "switch", "-q", "next")
	commits(t, dir, "n2")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.1 2>1.3 4<1.7: PR{v2 starter-v1} [+4] p5 merge hotfix(2) PR2(8){origin/main main}",
		"head next: f1{v1} f2 f3 merge main(7) [+3] f7 f8{features} n1 n2*",
		"merged hotfix 0<0.2 0>0.3: h1{v3}")
}

// 新しいほうから3つのタグは、離れていても必ず出ること。それより古いものも、点になっていれば名前が出ること
func TestGraphNewestTags(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 9, "tag", "v1")
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	for i, v := range []string{"v2", "v3", "v4"} { // PR をマージした main のコミットにタグを付け、features には取り込まない
		commits(t, dir, "f"+v)
		gitAt(t, dir, 1, "switch", "-q", "main")
		gitAt(t, dir, 7-i, "merge", "-q", "--no-ff", "-m", "PR "+v, "features")
		if v == "v3" { // 注釈付きのタグ
			gitAt(t, dir, 7-i, "tag", "-a", "-m", v, v)
		} else {
			gitAt(t, dir, 7-i, "tag", v)
		}
		gitAt(t, dir, 1, "switch", "-q", "features")
	}
	gitAt(t, dir, 1, "push", "-q", "origin", "main", "features")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.2 1<1.3 2<1.4: PR v2{v2} PR v3{v3} PR v4{origin/main main v4}",
		"head features: m2 m3{v1} fv2 fv3 fv4{origin/features}")

	// 1本の線の上で離れているもの
	dir = newRepo(t)
	for i, v := range []string{"v1", "v2", "v3", "v4"} {
		for k := range 5 {
			gitAt(t, dir, 9-i, "commit", "-q", "--allow-empty", "-m", fmt.Sprint(v, "-", k))
		}
		gitAt(t, dir, 9-i, "tag", v)
	}
	commits(t, dir, "a", "b", "c", "d", "e")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	wantGraph(t, detail(t, dir),
		"origin origin/main: v2-4{v2} [+4] v3-4{v3} [+4] v4-4{v4} a b c d e{main origin/main}")
}

// まとめた点の中身が、数・順・名前とも、まとめる前のものになっていること
func TestGraphInner(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 9, "branch", "old")
	commits(t, dir, "c1", "c2")
	gitAt(t, dir, 8, "tag", "-a", "-m", "x", "v0") // 新しいほうの3つに入らないタグ
	gitAt(t, dir, 8, "switch", "-q", "-c", "side")
	commits(t, dir, "s1", "s2")
	gitAt(t, dir, 8, "switch", "-q", "main")
	gitAt(t, dir, 8, "merge", "-q", "--no-ff", "-m", "merge", "side")
	gitAt(t, dir, 8, "branch", "-q", "-D", "side")
	commits(t, dir, "c3", "c4")
	for _, tag := range []string{"w0", "w1", "w2"} {
		commits(t, dir, tag)
		gitAt(t, dir, 1, "tag", tag)
	}
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	d := detail(t, dir)
	wantGraph(t, d, "origin origin/main: m3{old} [+6] c4 w0{w0} w1{w1} w2{main origin/main w2}")
	for _, n := range d.Graph.Lanes[0].Nodes {
		if !n.Fold {
			if n.Inner != nil {
				t.Errorf("まとめていない点に中身がある: %+v", n)
			}
			continue
		}
		if got, want := draw(&Graph{Lanes: []Lane{{Nodes: n.Inner}}})[0], " : c1 c2{v0} merge(3) c3"; got != want {
			t.Errorf("中身: %q、ほしいのは %q", got, want)
		}
	}
}

// 中身が多いときは、数はそのままで、新しいほうだけを渡すこと
func TestFoldItemsMany(t *testing.T) {
	var items []chainItem
	for i := range graphInner + 50 {
		items = append(items, chainItem{hash: fmt.Sprint(i), commits: 2})
	}
	nodes, _ := foldItems(items, map[int]bool{0: true, len(items) - 1: true}, nil)
	if len(nodes) != 3 || nodes[1].Commits != 2*(graphInner+48) {
		t.Fatalf("%+v", nodes)
	}
	in := nodes[1].Inner
	if len(in) != graphInner || in[0].Hash != "49" || in[len(in)-1].Hash != fmt.Sprint(graphInner+48) {
		t.Errorf("%d 個、%s から %s", len(in), in[0].Hash, in[len(in)-1].Hash)
	}
}

// マージで取り込んだコミットにだけ付いたタグは、線にせず、取り込んだマージの点に出ること
func TestGraphTagsInMerge(t *testing.T) {
	dir := newRepo(t)
	side := func(name, tag string) {
		gitAt(t, dir, 1, "switch", "-q", "-c", "side")
		commits(t, dir, name+"1", name+"2")
		gitAt(t, dir, 1, "tag", tag)
		commits(t, dir, name+"3")
		gitAt(t, dir, 1, "switch", "-q", "-")
		gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge "+name, "side")
		gitAt(t, dir, 1, "branch", "-q", "-D", "side")
	}
	side("a", "v1")
	commits(t, dir, "m4", "m5", "m6", "m7", "m8", "m9")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	wantGraph(t, detail(t, dir),
		"origin origin/main: merge a(4){v1} [+2] m6 m7 m8 m9{main origin/main}")

	// 今のブランチに無いものは、origin/main のマージの点に出る
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1")
	gitAt(t, dir, 1, "switch", "-q", "main")
	side("b", "v2")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	gitAt(t, dir, 1, "switch", "-q", "features")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.4: merge b(4){origin/main main v2}",
		"head features: merge a(4){v1} [+3] m7 m8 m9 f1*")

	// そのあと今のブランチが main を取り込んでも、main のほうに出る
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge main", "main")
	commits(t, dir, "f2")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.2 0>1.4: merge b(4){origin/main main v2}",
		"head features: merge a(4){v1} [+5] m9 f1* merge main* f2*")
}

// 取り込み済みのブランチが、点の名前か、取り込んだ所までの線で出ること
func TestGraphMerged(t *testing.T) {
	dir := newRepo(t)
	gitAt(t, dir, 1, "branch", "old", "main~1")
	gitAt(t, dir, 1, "switch", "-q", "-c", "features")
	commits(t, dir, "f1")
	gitAt(t, dir, 1, "switch", "-q", "-c", "inner")
	commits(t, dir, "i1", "i2")
	gitAt(t, dir, 1, "switch", "-q", "features")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge inner", "inner")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "PR", "features")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	// ほかの線に取り込まれたものは、その線につなぐ
	wantGraph(t, detail(t, dir),
		"origin origin/main: m1 m2{old} m3 PR(5){main origin/main}",
		"merged features 0<0.2 1>0.3: f1 merge inner(3)",
		"merged inner 0<1.0 1>1.1: i1 i2")

	// 今のブランチには無く、origin/main にだけ取り込まれている
	gitAt(t, dir, 1, "switch", "-q", "-c", "next", "old")
	commits(t, dir, "n1")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.1: m3 PR(5){origin/main main}",
		"head next: m1 m2{old} n1*",
		"merged features 0<0.0 1>0.1: f1 merge inner(3)",
		"merged inner 0<2.0 1>2.1: i1 i2")

	// 今のブランチが先に取り込んだものは、origin/main がそのあとに取り込んでいても、今のブランチにつなぐ
	gitAt(t, dir, 1, "branch", "-q", "-D", "inner", "features")
	gitAt(t, dir, 1, "switch", "-q", "-c", "side", "old")
	commits(t, dir, "s1")
	gitAt(t, dir, 1, "switch", "-q", "next")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	gitAt(t, dir, 1, "switch", "-q", "main")
	gitAt(t, dir, 1, "merge", "-q", "--no-ff", "-m", "PR2", "next")
	gitAt(t, dir, 1, "push", "-q", "origin", "main")
	gitAt(t, dir, 1, "switch", "-q", "next")
	wantGraph(t, detail(t, dir),
		"origin origin/main 0<1.1 2<1.3: m3 PR(5) PR2{origin/main main}",
		"head next: m1 m2{old} n1 merge side(2)",
		"merged side 0<1.1 0>1.3: s1")
}

func TestGraphNoOrigin(t *testing.T) {
	dir := t.TempDir()
	gitAt(t, dir, 1, "init", "-q", "-b", "main")
	if d := detail(t, dir); len(d.Graph.Lanes) != 0 || len(d.Work) != 0 {
		t.Errorf("コミットが無い: %+v", d.Graph)
	}
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	gitAt(t, dir, 1, "add", ".")
	d := detail(t, dir)
	if len(d.Work) != 1 || d.Work[0] != (File{Path: "a.txt", Status: "A", Add: 1}) {
		t.Errorf("最初のコミットの前の変更: %+v", d.Work)
	}
	if x, err := FileDiff(dir, FromWork, d.Work[0]); err != nil || !reflect.DeepEqual(x.Lines, []string{"@@ -0,0 +1 @@", "+a"}) {
		t.Errorf("%+v, %v", x, err)
	}
	commits(t, dir, "c1", "c2", "c3", "c4", "c5", "c6", "c7")
	wantGraph(t, detail(t, dir), "head main: c3 c4 c5 c6 c7")
}

func TestDetailFiles(t *testing.T) {
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "1\n2 変えた\n3\n")
	write(t, filepath.Join(dir, "日本語 名前.txt"), "x\ny\n")
	write(t, filepath.Join(dir, "old.txt"), strings.Repeat("長い中身\n", 20))
	write(t, filepath.Join(dir, "go.sum"), "a\n")
	write(t, filepath.Join(dir, "b.bin"), "a\x00b")
	gitAt(t, dir, 1, "add", ".")
	commits(t, dir, "変えた\n\n本文\n2 行目")
	gitAt(t, dir, 1, "mv", "old.txt", "new.txt")
	commits(t, dir, "名前")
	os.Remove(filepath.Join(dir, "a.txt"))
	write(t, filepath.Join(dir, "new.txt"), strings.Repeat("長い中身\n", 20)+"足した\n")
	write(t, filepath.Join(dir, "[a].txt"), "新しい\n")
	write(t, filepath.Join(dir, "big.txt"), strings.Repeat("行\n", 1000))
	write(t, filepath.Join(dir, "sub/c.txt"), "c\n")

	d := detail(t, dir)
	find := func(fs []File, path string) File {
		t.Helper()
		for _, f := range fs {
			if f.Path == path {
				return f
			}
		}
		t.Fatalf("%s が無い: %+v", path, fs)
		return File{}
	}
	if !d.Pushes || len(d.Push) != 5 {
		t.Errorf("未push のもの: %+v", d.Push)
	}
	if f := find(d.Push, "日本語 名前.txt"); f.Status != "A" || f.Add != 2 {
		t.Errorf("%+v", f)
	}
	if f := find(d.Push, "b.bin"); !f.Binary {
		t.Errorf("%+v", f)
	}
	if f := find(d.Push, "go.sum"); !f.Generated {
		t.Errorf("%+v", f)
	}
	if f := find(d.Work, "a.txt"); f.Status != "D" || f.Del != 3 {
		t.Errorf("%+v", f)
	}

	diff := func(source string, f File) *Diff {
		t.Helper()
		x, err := FileDiff(dir, source, f)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if x := diff(FromPush, find(d.Push, "a.txt")); !reflect.DeepEqual(x.Lines, []string{"@@ -1,3 +1,3 @@", " 1", "-2", "+2 変えた", " 3"}) {
		t.Errorf("%q", x.Lines)
	}
	if x := diff(FromWork, find(d.Work, "[a].txt")); !reflect.DeepEqual(x.Lines, []string{"+新しい"}) {
		t.Errorf("%q", x.Lines)
	}
	if x := diff(FromWork, find(d.Work, "big.txt")); !x.Cut || len(x.Lines) != diffLines {
		t.Errorf("長いファイル: %v %d", x.Cut, len(x.Lines))
	}
	for _, x := range []*Diff{diff(FromPush, find(d.Push, "b.bin")), diff(FromPush, find(d.Push, "go.sum")), diff(FromWork, find(d.Work, "sub/"))} {
		if x.Note == "" || len(x.Lines) != 0 {
			t.Errorf("%+v", x)
		}
	}

	// コミットを選んだとき
	head := append(d.Graph.Lanes[0].Nodes, d.Graph.Lanes[1].Nodes...)
	c, err := ShowCommit(dir, head[len(head)-1].Hash)
	if err != nil || len(c.Files) != 1 || c.Files[0].Status != "R" || c.Files[0].Old != "old.txt" || c.Files[0].Path != "new.txt" {
		t.Fatalf("%+v, %v", c, err)
	}
	if x := diff(head[len(head)-1].Hash, c.Files[0]); x.Note == "" {
		t.Errorf("名前だけの変更: %+v", x)
	}
	if c, err = ShowCommit(dir, head[len(head)-2].Hash); err != nil || c.Body != "本文\n2 行目" || c.Commit.Subject != "変えた" {
		t.Errorf("%+v, %v", c, err)
	}
	if c, err = ShowCommit(dir, head[0].Hash); err != nil || len(c.Files) != 1 {
		t.Errorf("最初のコミット: %+v, %v", c, err)
	}

	for _, f := range []File{{Path: "../x"}, {Path: "/etc/passwd"}, {Path: "a", Old: "../x"}} {
		if _, err := FileDiff(dir, FromWork, f); err == nil {
			t.Errorf("フォルダの外を読めた: %+v", f)
		}
	}
	for _, h := range []string{"--output=x", "HEAD", ""} {
		if _, err := ShowCommit(dir, h); err == nil {
			t.Errorf("%q を渡せた", h)
		}
		if _, err := FileDiff(dir, h, File{Path: "a.txt"}); err == nil {
			t.Errorf("%q を渡せた", h)
		}
	}
}

func TestFetch(t *testing.T) {
	dir := newRepo(t)
	other := filepath.Join(filepath.Dir(dir), "other")
	gitAt(t, filepath.Dir(dir), 1, "clone", "-q", filepath.Join(filepath.Dir(dir), "origin.git"), other)
	commits(t, other, "ほかの PC から")
	gitAt(t, other, 1, "push", "-q", "origin", "main")
	if d := detail(t, dir); d.App.Git.Behind != 0 {
		t.Fatalf("取得の前: %+v", d.App.Git)
	}
	if err := Fetch(dir); err != nil {
		t.Fatal(err)
	}
	d := detail(t, dir)
	if d.App.Git.Behind != 1 || d.App.Git.FetchedAt == nil {
		t.Errorf("取得のあと: %+v", d.App.Git)
	}
	wantGraph(t, d, "origin origin/main: m1 m2 m3{main} ほかの PC から{origin/main}")
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	if err := os.Chtimes(filepath.Join(dir, ".git", "FETCH_HEAD"), old, old); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, 1, "remote", "set-url", "origin", filepath.Join(dir, "nai"))
	if err := Fetch(dir); err == nil || !strings.Contains(err.Error(), "取得できませんでした") {
		t.Errorf("無い origin: %v", err)
	}
	if after := detail(t, dir).App.Git.FetchedAt; after == nil || !after.Equal(old) {
		t.Errorf("取得に失敗したのに、取得した時刻が %v から %v に変わった", old, after)
	}
}

// まとめて取得するときは、名前やパスワードを聞くプログラムを動かさないこと
func TestFetchQuietDoesNotAsk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("聞くプログラムをシェルスクリプトで作るため")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	dir := newRepo(t)
	asked, ask := filepath.Join(t.TempDir(), "asked"), filepath.Join(t.TempDir(), "ask.sh")
	if err := os.WriteFile(ask, []byte("#!/bin/sh\necho x >> '"+asked+"'\necho x\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, 1, "remote", "set-url", "origin", srv.URL+"/x.git")
	t.Setenv("GIT_ASKPASS", ask)
	t.Setenv("SSH_ASKPASS", ask)
	t.Setenv("GIT_CONFIG_COUNT", "0") // 動かす環境が credential.interactive を切っていても、聞くように
	if err := FetchQuiet(dir); err == nil {
		t.Error("取得できたことになっている")
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("FetchQuiet が聞いた")
	}
	if err := Fetch(dir); err == nil {
		t.Error("取得できたことになっている")
	}
	if _, err := os.Stat(asked); err != nil {
		t.Error("Fetch は聞くはず")
	}
}
