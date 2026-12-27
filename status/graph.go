package status

// コミットのグラフ。今のブランチを真ん中の1本にして、そこから分かれているブランチと、origin との境目が分かる分だけを出す。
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
	Kind  string `json:"kind"`  // head: 今のブランチ / origin: origin のブランチ / branch: 手元のブランチ / worktree: どのブランチにも無い worktree のコミット
	From  int    `json:"from"`  // 先頭の線の何番目の点から分かれたか。先頭の線と、つながっていない線は -1
	Nodes []Node `json:"nodes"` // 古い順
}

type Node struct {
	Hash    string   `json:"hash"` // まとめた点なら空
	Commits int      `json:"commits"`
	Fold    bool     `json:"fold"`
	Local   bool     `json:"local"` // origin のどのブランチにも無い
	Refs    []string `json:"refs"`
	Merged  []string `json:"merged"` // マージで取り込んだコミットに付いているタグ。取り込んだマージの点に出す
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
	merged := map[string][]string{} // Node.Merged。コミットの完全なハッシュ → タグ
	onChain := func(h string) bool { _, ok := index[h]; return ok }
	// 線の上で一番新しいタグと、取り込んだものも含めて一番新しいタグ
	onLine, _ := git(dir, "describe", "--tags", "--abbrev=0", "--first-parent", "HEAD") // タグが無ければ失敗する
	newest, err := newestTag(dir, "--merged", "HEAD")
	if err != nil {
		return nil, err
	}
	for _, tag := range []string{onLine, newest} {
		if err := placeTag(dir, tag, "HEAD", onChain, refs, merged); err != nil {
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
	for _, names := range []map[string][]string{refs, merged} {
		for h := range names {
			if i, ok := index[h]; ok {
				reach(i)
			}
		}
	}

	type branch struct {
		lane Lane
		at   int // 分かれた所(chain の番号)。つながっていなければ len(chain)
		head string
	}
	var branches []branch
	seen := map[string]bool{}
	add := func(name, kind, ref string) error {
		s, err := gitRaw(dir, "rev-parse", ref+"^{commit}")
		if err != nil {
			return err
		}
		head := strings.TrimSpace(s)
		if seen[head] {
			return nil
		}
		seen[head] = true
		if n, err := countCommits(dir, head, "--not", "HEAD"); err != nil || n == 0 {
			return err // もう今のブランチに入っている
		}
		at, err := countCommits(dir, "--first-parent", "HEAD", "--not", head)
		if err != nil {
			return err
		}
		if at < len(chain) {
			reach(at)
		}
		branches = append(branches, branch{Lane{Name: name, Kind: kind, From: -1}, at, head})
		return nil
	}
	for _, b := range []string{defaultBranch(dir), g.Upstream} {
		if b != "" {
			if err := add(b, "origin", "refs/remotes/"+b); err != nil {
				return nil, err
			}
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
		if refs[it.hash] != nil || merged[it.hash] != nil || i+1 < len(items) && !it.local && items[i+1].local {
			keep[i] = true
		}
	}
	for _, b := range branches {
		if b.at < len(chain) {
			keep[last-b.at] = true
		}
	}
	name := g.Branch
	if name == "" {
		name = "(ブランチに居ない)"
	}
	nodes, where := foldItems(items, keep, refs)
	lanes := []Lane{{Name: name, Kind: "head", From: -1, Nodes: nodes}}

	// 分かれているブランチの線
	for _, b := range branches {
		mine := map[string]bool{}
		if g.Remote != "" {
			s, err := gitRaw(dir, "rev-list", b.head, "--not", "HEAD", "--remotes=origin")
			if err != nil {
				return nil, err
			}
			for _, h := range strings.Fields(s) {
				mine[h] = true
			}
		}
		items, err := chainItems(dir, b.head, []string{"--not", "HEAD"}, func(h string) bool { return mine[h] })
		if err != nil {
			return nil, err
		}
		// このブランチにだけあるタグの、一番新しいもの
		tag, err := newestTag(dir, "--merged", b.head, "--no-merged", "HEAD")
		if err != nil {
			return nil, err
		}
		on := func(h string) bool { return slices.ContainsFunc(items, func(x chainItem) bool { return x.hash == h }) }
		if err := placeTag(dir, tag, b.head, on, refs, merged); err != nil {
			return nil, err
		}
		keep := map[int]bool{}
		for i, it := range items {
			keep[i] = i >= len(items)-graphBranch || refs[it.hash] != nil || merged[it.hash] != nil
		}
		b.lane.Nodes, _ = foldItems(items, keep, refs)
		if b.at < len(chain) {
			b.lane.From = where[last-b.at]
		}
		lanes = append(lanes, b.lane)
	}
	for _, l := range lanes {
		for i := range l.Nodes {
			l.Nodes[i].Merged = merged[l.Nodes[i].Hash]
		}
	}
	out.Lanes = lanes
	return out, fillCommits(dir, lanes)
}

// graphRefs は点に付ける名前。コミットの完全なハッシュ → 名前。
// ブランチの名前は origin との差に関わるものだけにする。タグは placeTag で足す。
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
	s, err := gitRaw(dir, append([]string{"tag", "--sort=-creatordate"}, filter...)...)
	tag, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(tag), err
}

// placeTag は tag と、同じコミットに付いているほかのタグを、head の線の点に付ける。onChain はその線の上のコミットか。
// 線の上のコミットに付いていれば refs に、マージで取り込んだ側に付いていれば、取り込んだマージの merged に入れる。
func placeTag(dir, tag, head string, onChain func(string) bool, refs, merged map[string][]string) error {
	if tag == "" {
		return nil
	}
	s, err := gitRaw(dir, "rev-parse", "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return err
	}
	at, to := strings.TrimSpace(s), refs
	if s, err = gitRaw(dir, "tag", "--points-at", at, "--sort=-version:refname"); err != nil {
		return err
	}
	tags := strings.Fields(s)
	if !onChain(at) {
		if s, err = gitRaw(dir, "rev-list", "--topo-order", "--ancestry-path", at+".."+head); err != nil {
			return err
		}
		at = ""
		for _, h := range strings.Fields(s) { // 新しい順なので、最後に残るのが、初めて取り込んだマージ
			if onChain(h) {
				at = h
			}
		}
		if at == "" {
			return nil
		}
		to = merged
	}
	if !slices.Contains(to[at], tags[0]) {
		to[at] = append(to[at], tags...)
	}
	return nil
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
