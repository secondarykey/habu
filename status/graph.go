package status

// コミットのグラフ。今のブランチを真ん中の1本にして、そこから分かれているブランチと、origin との境目が分かる分だけを出す。
// main と一番新しいタグは、どこにあるかを見失わないように、マージで取り込んだあとも線を残す(マージの点へ合流させる)。
//
// 1本の線は、そのブランチの最初の親をたどったもの(マージで取り込んだコミットは、マージの点の Commits に数える)。
// 名前の付いた点・分かれ目・origin との境目・新しい数個だけを点にし、残りは Fold の数にまとめる。

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	graphRecent = 4 // 今のブランチの、まとめずに出す新しいコミットの数
	graphBranch = 3 // ほかのブランチの、同じ数
	graphLanes  = 6 // 今のブランチのほかに出す線の数。超えた分は Graph.More
	graphMin    = 5 // origin との差が無くても、これだけは前のコミットを出す
)

type Graph struct {
	Lanes []Lane `json:"lanes"` // 先頭が今のブランチ。残りは分かれた所が新しい順
	More  int    `json:"more"`  // 出しきれなかったブランチの数
}

type Lane struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // head: 今のブランチ / origin: origin のブランチ / branch: 手元のブランチ / tagged: タグ / worktree: どのブランチにも無い worktree のコミット
	From  int    `json:"from"`  // 先頭の線の何番目の点から分かれたか。先頭の線と、つながっていない線は -1
	Into  int    `json:"into"`  // 先頭の線の何番目の点(マージ)で取り込まれたか。取り込まれていなければ -1
	Nodes []Node `json:"nodes"` // 古い順
}

type Node struct {
	Hash    string   `json:"hash"` // まとめた点なら空
	Commits int      `json:"commits"`
	Fold    bool     `json:"fold"`
	Local   bool     `json:"local"` // origin のどのブランチにも無い
	Refs    []string `json:"refs"`
	Commit  *Commit  `json:"commit"`
}

// chainItem は線の上のコミット1つ。
type chainItem struct {
	hash    string // 省略しないハッシュ
	commits int    // マージで取り込んだものも含めた数
	local   bool
}

func graphOf(dir string, g *GitStatus) (*Graph, error) {
	out := &Graph{Lanes: []Lane{}}
	if g.LastCommit == nil {
		return out, nil
	}
	s, err := gitRaw(dir, "rev-list", "--first-parent", "HEAD")
	if err != nil {
		return nil, err
	}
	chain := strings.Fields(s) // 新しい順
	index := make(map[string]int, len(chain))
	for i, h := range chain {
		index[h] = i
	}
	refs := graphRefs(dir, g)
	// 今のブランチの線の上で一番新しいタグ(無ければ失敗する)と、取り込んだものも含めて一番新しいタグ
	onLine, _ := git(dir, "describe", "--tags", "--abbrev=0", "--first-parent", "HEAD")
	newest, err := newestTag(dir, "--merged", "HEAD")
	if err != nil {
		return nil, err
	}
	for _, tag := range []string{onLine, newest} {
		if err := addTag(dir, tag, refs); err != nil {
			return nil, err
		}
	}

	// どこまでさかのぼるか。origin との境目・origin のブランチ・分かれ目が入る所まで
	start := graphMin - 1
	reach := func(i int) {
		if i > start {
			start = i
		}
	}
	local := map[string]bool{}
	if g.Remote != "" {
		if s, err = gitRaw(dir, "rev-list", "HEAD", "--not", "--remotes=origin"); err != nil {
			return nil, err
		}
		for _, h := range strings.Fields(s) {
			local[h] = true
		}
		n := 0
		for n < len(chain) && local[chain[n]] {
			n++
		}
		reach(n)
	}
	for h := range refs {
		if i, ok := index[h]; ok {
			reach(i)
		}
	}

	type branch struct {
		lane  Lane
		at    int // 分かれた所(chain の番号)。つながっていなければ len(chain)
		into  int // 取り込んだマージ(chain の番号)。無ければ -1
		items []chainItem
	}
	var branches []branch
	seen := map[string]bool{}
	shown := func(h string) bool {
		_, ok := index[h]
		return ok || slices.ContainsFunc(branches, func(b branch) bool {
			return slices.ContainsFunc(b.items, func(x chainItem) bool { return x.hash == h })
		})
	}
	add := func(name, kind, ref string) error {
		head, err := commitOf(dir, ref)
		if err != nil || seen[head] {
			return err
		}
		seen[head] = true
		if _, ok := index[head]; ok {
			return nil // 今のブランチの線の上にある
		}
		b := branch{Lane{Name: name, Kind: kind, From: -1, Into: -1}, 0, -1, nil}
		before := "HEAD" // 線に出すのは、これに入っていないコミット
		if n, err := countCommits(dir, head, "--not", "HEAD"); err != nil {
			return err
		} else if n == 0 {
			s, err := gitRaw(dir, "rev-list", "--topo-order", "--ancestry-path", head+"..HEAD")
			if err != nil {
				return err
			}
			for _, h := range strings.Fields(s) { // 新しい順なので、最後に残るのが、初めて取り込んだマージ
				if i, ok := index[h]; ok {
					b.into = i
				}
			}
			if b.into < 0 {
				return nil
			}
			reach(b.into)
			before = chain[b.into] + "^1"
		}
		if b.at, err = countCommits(dir, "--first-parent", "HEAD", "--not", head); err != nil {
			return err
		}
		if b.at < len(chain) {
			reach(b.at)
		}
		mine := map[string]bool{}
		if g.Remote != "" {
			s, err := gitRaw(dir, "rev-list", head, "--not", before, "--remotes=origin")
			if err != nil {
				return err
			}
			for _, h := range strings.Fields(s) {
				mine[h] = true
			}
		}
		if b.items, err = chainItems(dir, head, []string{"--not", before}, func(h string) bool { return mine[h] }); err != nil {
			return err
		}
		branches = append(branches, b)
		return nil
	}
	addIfHidden := func(name, kind, ref string) error {
		if h, err := commitOf(dir, ref); err != nil || shown(h) {
			return err
		}
		return add(name, kind, ref)
	}

	base := defaultBranch(dir)
	if base != "" {
		if err := add(base, "origin", "refs/remotes/"+base); err != nil {
			return nil, err
		}
	}
	if g.Upstream != "" {
		if n, err := countCommits(dir, "refs/remotes/"+g.Upstream, "--not", "HEAD"); err != nil {
			return nil, err
		} else if n > 0 {
			if err := add(g.Upstream, "origin", "refs/remotes/"+g.Upstream); err != nil {
				return nil, err
			}
		}
	}
	if main := strings.TrimPrefix(base, "origin/"); main != "" && main != g.Branch {
		if _, err := git(dir, "rev-parse", "--verify", "-q", "refs/heads/"+main); err == nil {
			if err := addIfHidden(main, "branch", "refs/heads/"+main); err != nil {
				return nil, err
			}
		}
	}
	if newest != "" {
		if err := addIfHidden(newest, "tagged", "refs/tags/"+newest); err != nil {
			return nil, err
		}
	}
	for _, b := range g.Unmerged {
		if err := add(b.Name, "branch", "refs/heads/"+b.Name); err != nil {
			return nil, err
		}
	}
	for _, w := range g.Worktrees {
		if w.LooseCommits > 0 {
			if err := add(filepath.Base(w.Path), "worktree", w.Head); err != nil {
				return nil, err
			}
		}
	}
	// 取り込んでいないブランチにだけあるタグの、一番新しいもの
	for _, b := range slices.Clone(branches) {
		if b.into >= 0 {
			continue
		}
		tag, err := newestTag(dir, "--merged", b.items[len(b.items)-1].hash, "--no-merged", "HEAD")
		if err != nil {
			return nil, err
		}
		if tag == "" {
			continue
		}
		if err := addTag(dir, tag, refs); err != nil {
			return nil, err
		}
		if err := addIfHidden(tag, "tagged", "refs/tags/"+tag); err != nil {
			return nil, err
		}
	}
	if len(branches) > graphLanes {
		out.More = len(branches) - graphLanes
		branches = branches[:graphLanes]
	}
	sort.SliceStable(branches, func(i, j int) bool { return branches[i].at < branches[j].at })

	// 今のブランチの線
	start = min(start, len(chain)-1)
	not := []string{}
	if start+1 < len(chain) {
		not = append(not, "--not", chain[start+1])
	}
	items, err := chainItems(dir, "HEAD", not, func(h string) bool { return local[h] })
	if err != nil {
		return nil, err
	}
	keep := map[int]bool{0: true}
	last := len(items) - 1
	for i := last; i >= 0 && i > last-graphRecent; i-- {
		keep[i] = true
	}
	for i, it := range items {
		if refs[it.hash] != nil || i+1 < len(items) && !it.local && items[i+1].local {
			keep[i] = true
		}
	}
	for _, b := range branches {
		if b.at < len(chain) {
			keep[last-b.at] = true
		}
		if b.into >= 0 {
			keep[last-b.into] = true
		}
	}
	name := g.Branch
	if name == "" {
		name = "(ブランチに居ない)"
	}
	nodes, where := foldItems(items, keep, refs)
	lanes := []Lane{{Name: name, Kind: "head", From: -1, Into: -1, Nodes: nodes}}

	// ほかの線
	for _, b := range branches {
		keep := map[int]bool{}
		for i, it := range b.items {
			keep[i] = i >= len(b.items)-graphBranch || refs[it.hash] != nil
		}
		b.lane.Nodes, _ = foldItems(b.items, keep, refs)
		if b.at < len(chain) {
			b.lane.From = where[last-b.at]
		}
		if b.into >= 0 {
			b.lane.Into = where[last-b.into]
		}
		lanes = append(lanes, b.lane)
	}
	out.Lanes = lanes
	return out, fillCommits(dir, lanes)
}

// graphRefs は点に付ける名前。コミットの完全なハッシュ → 名前。
// ブランチの名前は origin との差に関わるものだけにする。タグは addTag で足す。
func graphRefs(dir string, g *GitStatus) map[string][]string {
	out := map[string][]string{}
	base := defaultBranch(dir)
	names := []string{"refs/remotes/" + g.Upstream, "refs/remotes/" + base, "refs/heads/" + strings.TrimPrefix(base, "origin/")}
	done := map[string]bool{"refs/remotes/": true, "refs/heads/": true, "refs/heads/" + g.Branch: true}
	for _, n := range names {
		if done[n] {
			continue
		}
		done[n] = true
		if h, err := git(dir, "rev-parse", "--verify", "-q", n+"^{commit}"); err == nil {
			short := n[strings.Index(n[5:], "/")+6:]
			out[h] = append(out[h], short)
		}
	}
	return out
}

// newestTag は filter に当てはまる、一番新しいタグ。無ければ空。
// (git describe はコミットの日時をもとに近さを見積もるので、マージの先のタグは選び損ねることがある)
func newestTag(dir string, filter ...string) (string, error) {
	s, err := gitRaw(dir, append([]string{"tag", "--sort=-version:refname", "--sort=-creatordate"}, filter...)...)
	tag, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(tag), err
}

// addTag は、tag のコミットに付いているタグを全部、refs に入れる。
func addTag(dir, tag string, refs map[string][]string) error {
	if tag == "" {
		return nil
	}
	h, err := commitOf(dir, "refs/tags/"+tag)
	if err != nil || slices.Contains(refs[h], tag) {
		return err
	}
	s, err := gitRaw(dir, "tag", "--points-at", h, "--sort=-version:refname")
	refs[h] = append(refs[h], strings.Fields(s)...)
	return err
}

func commitOf(dir, ref string) (string, error) {
	s, err := gitRaw(dir, "rev-parse", ref+"^{commit}")
	return strings.TrimSpace(s), err
}

// chainItems は head から最初の親をたどった線を、古い順に返す。not より前は見ない。
func chainItems(dir, head string, not []string, local func(string) bool) ([]chainItem, error) {
	s, err := gitRaw(dir, append([]string{"rev-list", "--topo-order", "--parents", head}, not...)...)
	if err != nil {
		return nil, err
	}
	parents := map[string][]string{}
	first := ""
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if first == "" {
			first = f[0]
		}
		parents[f[0]] = f[1:]
	}
	var chain []string
	for h := first; h != ""; {
		p, ok := parents[h]
		if !ok {
			break
		}
		chain = append(chain, h)
		if len(p) == 0 {
			break
		}
		h = p[0]
	}
	// 古いほうから順に、まだ数えていない先祖を数える。
	// origin に無いマージが origin にあるものを取り込んでいたら、それは数えない(合計を未push の数に合わせる)
	items := make([]chainItem, 0, len(chain))
	seen := map[string]bool{}
	for i := len(chain) - 1; i >= 0; i-- {
		n, stack := 0, []string{chain[i]}
		for len(stack) > 0 {
			h := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			p, ok := parents[h]
			if !ok || seen[h] {
				continue
			}
			seen[h] = true
			if local(h) || !local(chain[i]) {
				n++
			}
			stack = append(stack, p...)
		}
		items = append(items, chainItem{chain[i], n, local(chain[i])})
	}
	return items, nil
}

// foldItems は keep でない並びを1つの点にまとめる。where は items の番号 → 点の番号。
// 1つだけならまとめず、origin にあるものと無いものは混ぜない。
func foldItems(items []chainItem, keep map[int]bool, refs map[string][]string) (nodes []Node, where []int) {
	where = make([]int, len(items))
	for i := 0; i < len(items); {
		j := i
		for j < len(items) && !keep[j] && items[j].local == items[i].local {
			j++
		}
		if j-i > 1 {
			n := Node{Fold: true, Local: items[i].local, Refs: []string{}}
			for ; i < j; i++ {
				n.Commits += items[i].commits
				where[i] = len(nodes)
			}
			nodes = append(nodes, n)
			continue
		}
		r := refs[items[i].hash]
		if r == nil {
			r = []string{}
		}
		where[i] = len(nodes)
		nodes = append(nodes, Node{Hash: items[i].hash, Commits: items[i].commits, Local: items[i].local, Refs: r})
		i++
	}
	return
}

func fillCommits(dir string, lanes []Lane) error {
	args := []string{"log", "--no-walk=unsorted", "--format=%H%x00%h%x00%ct%x00%s"}
	for _, l := range lanes {
		for _, n := range l.Nodes {
			if n.Hash != "" {
				args = append(args, n.Hash)
			}
		}
	}
	s, err := gitRaw(dir, args...)
	if err != nil {
		return err
	}
	found := map[string]Commit{}
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if h, rest, ok := strings.Cut(l, "\x00"); ok {
			found[h] = parseCommit(rest)
		}
	}
	for _, l := range lanes {
		for i := range l.Nodes {
			if c, ok := found[l.Nodes[i].Hash]; ok {
				l.Nodes[i].Commit = &c
			}
		}
	}
	return nil
}
