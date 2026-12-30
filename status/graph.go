package status

// コミットのグラフ。今のブランチと origin の既定のブランチ(main)をもとにして、そこから分かれているブランチと、origin との境目が分かる分だけを出す。
// origin の既定のブランチ(main)と新しいタグ(graphTags 個)は、どこにあるかを見失わないように、マージで取り込んだあとも残す。
// タグは線にしない。どの線の上にも無いコミットのタグは、それを取り込んだマージの点に名前を出す。
//
// 1本の線は、そのブランチの最初の親をたどったもの(マージで取り込んだコミットは、マージの点の Commits に数える)。
// 名前の付いた点・分かれ目・origin との境目・新しい数個だけを点にし、残りは Fold の数にまとめる。

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/secondarykey/habu/lang"
)

const (
	graphRecent = 4   // 今のブランチの、まとめずに出す新しいコミットの数
	graphBranch = 3   // ほかのブランチの、同じ数
	graphLanes  = 6   // 今のブランチのほかに出す線の数。超えた分は Graph.More
	graphMin    = 5   // origin との差が無くても、これだけは前のコミットを出す
	graphTags   = 3   // 新しいほうから必ず出すタグの数。前の版からどこまで進んだかが分かるようにする
	graphInner  = 300 // まとめた点の中身を、新しいほうから何個まで画面に渡すか。画面では、点を押すと少しずつ出す
	graphMerged = 6   // 取り込み済みのブランチを、新しいほうから何本まで出すか。残りは一覧(GitStatus.Merged)だけに出す
)

type Graph struct {
	Lanes []Lane `json:"lanes"` // 上から出す順。origin の既定のブランチ、今のブランチ(前者の線の上にあるときは無く、点の名前だけ)、残りは分かれた所が新しい順
	More  int    `json:"more"`  // 出しきれなかったブランチの数
}

type Lane struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // head: 今のブランチ / origin: origin のブランチ / branch: 手元のブランチ / merged: 取り込み済みの手元のブランチ / worktree: どのブランチにも無い worktree のコミット
	Nodes []Node `json:"nodes"` // 古い順
	Links []Link `json:"links"` // ほかの線とのつながり
}

// Link は、線の点と、ほかの線の点とのつながり。
type Link struct {
	Node int  `json:"node"` // この線の何番目の点か
	Lane int  `json:"lane"` // 相手の線。Lanes の何番目か
	To   int  `json:"to"`   // 相手の線の何番目の点か
	Into bool `json:"into"` // この線を、相手の線がマージした。そうでなければ、相手の線から分かれたか、この線が相手の線をマージした
}

type Node struct {
	Hash    string   `json:"hash"` // まとめた点なら空
	Commits int      `json:"commits"`
	Fold    bool     `json:"fold"`
	Local   bool     `json:"local"` // origin のどのブランチにも無い
	Refs    []string `json:"refs"`
	Commit  *Commit  `json:"commit"`
	Inner   []Node   `json:"inner"` // まとめた点の中身。古い順で、多ければ新しいほうの graphInner 個だけ。まとめた点でなければ null
}

// eachNode は、まとめた点の中身も含めて、全部の点を fn に渡す。
func eachNode(lanes []Lane, fn func(n *Node)) {
	for _, l := range lanes {
		for i := range l.Nodes {
			n := &l.Nodes[i]
			fn(n)
			for k := range n.Inner {
				fn(&n.Inner[k])
			}
		}
	}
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
	name := g.Branch
	if name == "" {
		name = lang.T("(ブランチに居ない)", "(not on a branch)")
	}
	refs := graphRefs(dir, g)
	merged := g.Merged[:min(len(g.Merged), graphMerged)]
	for _, m := range merged {
		refs[m.tip] = append(refs[m.tip], m.Name)
	}
	base := defaultBranch(dir)
	// 幹。ほかの線は、これとのつながりで描く。ふつうは今のブランチの線で、
	// 今のブランチが main の線の上にある(同じか、遅れているだけの)ときは main の線にする
	tip := "HEAD"
	chain, index, err := firstParents(dir, tip) // 新しい順
	if err != nil {
		return nil, err
	}
	split := -1 // 今のブランチが main の線から先へ伸びているとき、main のある所(chain の番号)。そこで幹を2本に分ける
	if base != "" {
		h, err := commitOf(dir, "refs/remotes/"+base)
		if err != nil {
			return nil, err
		}
		if i, ok := index[h]; ok && i > 0 {
			split = i
		} else {
			c, x, err := firstParents(dir, "refs/remotes/"+base)
			if err != nil {
				return nil, err
			}
			if _, ok := x[chain[0]]; ok {
				refs[chain[0]] = append([]string{name}, refs[chain[0]]...)
				tip, chain, index = "refs/remotes/"+base, c, x
			}
		}
	}
	// 幹の上で一番新しいタグ(無ければ失敗する)と、取り込んだものも含めて一番新しいタグ
	onLine, _ := git(dir, "describe", "--tags", "--abbrev=0", "--first-parent", tip)
	newest, err := newestTag(dir, "--merged", tip)
	if err != nil {
		return nil, err
	}
	// 今のブランチか origin の既定のブランチに入っている、新しいタグ
	from := []string{"--merged", tip}
	if base != "" {
		from = append(from, "--merged", "refs/remotes/"+base)
	}
	tags, err := newestTags(dir, graphTags, from...)
	if err != nil {
		return nil, err
	}
	if newest != "" && !slices.Contains(tags, newest) {
		tags = append(tags, newest)
	}
	for _, tag := range append([]string{onLine}, tags...) {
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
		s, err := gitRaw(dir, "rev-list", tip, "--not", "--remotes=origin")
		if err != nil {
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
	if split > 0 {
		reach(split + graphBranch - 1)
	}

	// 線にするもの。先に書いたものほど優先する
	type want struct {
		name, kind, head string
		always           bool // ほかの線に出ていても、別の線にする
	}
	var wants []want
	ask := func(name, kind, ref string, always bool) error {
		h, err := commitOf(dir, ref)
		wants = append(wants, want{name, kind, h, always})
		return err
	}
	if base != "" {
		if err := ask(base, "origin", "refs/remotes/"+base, true); err != nil {
			return nil, err
		}
	}
	if g.Behind > 0 {
		if err := ask(g.Upstream, "origin", "refs/remotes/"+g.Upstream, true); err != nil {
			return nil, err
		}
	}
	if main := strings.TrimPrefix(base, "origin/"); main != "" && main != g.Branch {
		if _, err := git(dir, "rev-parse", "--verify", "-q", "refs/heads/"+main); err == nil {
			if err := ask(main, "branch", "refs/heads/"+main, false); err != nil {
				return nil, err
			}
		}
	}
	for _, b := range g.Unmerged {
		if err := ask(b.Name, "branch", "refs/heads/"+b.Name, true); err != nil {
			return nil, err
		}
	}
	for _, w := range g.Worktrees {
		if w.LooseCommits > 0 {
			if err := ask(filepath.Base(w.Path), "worktree", w.Head, true); err != nil {
				return nil, err
			}
		}
	}
	for _, m := range merged {
		wants = append(wants, want{m.Name, "merged", m.tip, false})
	}
	heads := []string{tip}
	for _, w := range wants {
		heads = append(heads, w.head)
	}
	rel, err := relate(dir, index, heads)
	if err != nil {
		return nil, err
	}
	// 取り込んでいないブランチにだけあるタグの、一番新しいもの
	for _, w := range slices.Clone(wants) {
		if _, merged := rel.into[w.head]; merged {
			continue
		}
		tag, err := newestTag(dir, "--merged", w.head, "--no-merged", tip)
		if err != nil {
			return nil, err
		}
		if err := addTag(dir, tag, refs); err != nil {
			return nil, err
		}
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	tagged := make([]string, len(tags)) // tags のコミット
	for i, tag := range tags {
		if tagged[i], err = commitOf(dir, "refs/tags/"+tag); err != nil {
			return nil, err
		}
	}
	mine := map[string]bool{}
	if g.Remote != "" {
		s, err := gitRaw(dir, append(append([]string{"rev-list"}, heads...), "--not", "--remotes=origin")...)
		if err != nil {
			return nil, err
		}
		for _, h := range strings.Fields(s) {
			mine[h] = true
		}
	}

	type branch struct {
		want
		items []chainItem
		on    *relation // 幹ではなくほかの線に取り込まれたものなら、その線との関係。値は、線の新しいほうからの番号
		into  string    // その線の head
	}
	var branches []branch
	seen := map[string]bool{}
	shown := func(h string) bool {
		return slices.ContainsFunc(branches, func(b branch) bool {
			return slices.ContainsFunc(b.items, func(x chainItem) bool { return x.hash == h })
		})
	}
	for _, w := range wants {
		if _, ok := index[w.head]; ok || seen[w.head] || !w.always && shown(w.head) {
			continue // 幹か、ほかの線の上にある
		}
		seen[w.head] = true
		if w.kind == "merged" { // 線の名前で分かる
			if refs[w.head] = slices.DeleteFunc(refs[w.head], func(r string) bool { return r == w.name }); len(refs[w.head]) == 0 {
				delete(refs, w.head)
			}
		}
		if w.kind == "merged" {
			// 先に決めた線に取り込まれていれば、そこへつなぐ。後ろのものほど、幹から遠い
			var found *branch
			for _, b := range slices.Backward(branches) {
				line := make(map[string]int, len(b.items))
				for i, it := range b.items {
					line[it.hash] = len(b.items) - 1 - i
				}
				on, err := relate(dir, line, []string{b.head, w.head})
				if err != nil {
					return nil, err
				}
				m, ok := on.into[w.head]
				if !ok {
					continue
				}
				merge := b.items[len(b.items)-1-m].hash
				if i, ok := rel.into[w.head]; ok {
					if j, ok := rel.into[merge]; !ok || i != j {
						continue // 幹のほうが、この線を通さずに先に取り込んでいる
					}
				}
				// 線の始まりより前に取り込まれていれば、何も残らない
				items, err := chainItems(dir, w.head, []string{"--not", merge + "^1"}, func(h string) bool { return mine[h] })
				if err != nil {
					return nil, err
				}
				if len(items) > 0 {
					found = &branch{w, items, on, b.head}
					break
				}
			}
			if found != nil {
				branches = append(branches, *found)
				continue
			}
		}
		// 線に出すのは、まだ取り込んでいないか、一番新しい所を取り込んだマージより前には無かったコミット
		into := -1
		if i, ok := rel.into[w.head]; ok {
			into = i
		}
		if w.name == base {
			// main は、手元の main と新しいタグが線に乗る所まで、取り込んだ分もさかのぼる
			onLine := map[string]bool{}
			for h := w.head; h != ""; h = rel.first[h] {
				onLine[h] = true
			}
			back := slices.Clone(tagged)
			for _, x := range wants {
				if !x.always {
					back = append(back, x.head)
				}
			}
			for _, h := range back {
				if _, ok := index[h]; !ok && onLine[h] {
					if i, ok := rel.into[h]; ok {
						into = max(into, i)
					}
				}
			}
		}
		before := tip
		if into >= 0 {
			before = chain[into] + "^1"
		}
		items, err := chainItems(dir, w.head, []string{"--not", before}, func(h string) bool { return mine[h] })
		if err != nil {
			return nil, err
		}
		branches = append(branches, branch{want: w, items: items})
	}
	if len(branches) > graphLanes {
		out.More = len(branches) - graphLanes
		branches = branches[:graphLanes]
	}
	// main を先頭に。残りは、分かれた所が新しい順
	sort.SliceStable(branches, func(i, j int) bool {
		a, b := branches[i], branches[j]
		if (a.name == base) != (b.name == base) {
			return a.name == base
		}
		return rel.from[a.items[0].hash] < rel.from[b.items[0].hash]
	})

	// どの線の上にも無いタグは、取り込んだマージの点に付ける
	for i, tag := range tags {
		h := tagged[i]
		if _, ok := index[h]; ok || shown(h) {
			continue
		}
		at := ""
		m, merged := rel.into[h]
		if merged {
			at = chain[m]
		}
		for _, b := range branches {
			if merged && b.name != base {
				continue
			}
			line := make(map[string]int, len(b.items))
			for i, it := range b.items {
				line[it.hash] = len(b.items) - 1 - i
			}
			on, err := relate(dir, line, []string{b.head})
			if err != nil {
				return nil, err
			}
			k, ok := on.into[h]
			if !ok {
				continue
			}
			x := b.items[len(b.items)-1-k].hash
			if merged {
				// main が取り込んだものを、今のブランチがそのあとに取り込んだときだけ、main のほうに付ける
				if j, ok := rel.into[x]; !ok || j != m {
					continue
				}
			}
			at = x
			break
		}
		if at == "" {
			continue // 線の数の上限で出していないブランチのもの
		}
		if err := addTagAt(dir, tag, at, refs); err != nil {
			return nil, err
		}
		if i, ok := index[at]; ok {
			reach(i)
		}
	}

	// 線ごとの、点にするものと、つながり(Link.Node は items の番号。Link.Lane は相手の branches の番号で、幹なら -1。Link.To は相手の items の番号で、幹なら chain の番号)
	keeps, links := make([]map[int]bool, len(branches)), make([][]Link, len(branches))
	for k, b := range branches {
		keep := map[int]bool{}
		n := len(b.items)
		on, lane := rel, -1
		if b.on != nil {
			on, lane = b.on, slices.IndexFunc(branches, func(x branch) bool { return x.head == b.into })
		}
		to := func(node, i int, into bool) Link { // i は相手の線の、新しいほうからの番号
			if lane >= 0 {
				i = len(branches[lane].items) - 1 - i
			}
			return Link{Node: node, Lane: lane, To: i, Into: into}
		}
		into := func(i int) int { // items[i] を取り込んだマージが、次のコミットを取り込んでいなければ、その番号
			m, ok := on.into[b.items[i].hash]
			if !ok {
				return -1
			}
			if i+1 < n {
				if next, ok := on.into[b.items[i+1].hash]; ok && next == m {
					return -1
				}
			}
			return m
		}
		merged := []int{} // 取り込まれた所
		for i, it := range b.items {
			keep[i] = i >= n-graphBranch || refs[it.hash] != nil
			if into(i) >= 0 {
				merged = append(merged, i)
			}
		}
		if len(merged) > 0 {
			keep[merged[0]], keep[merged[len(merged)-1]] = true, true
		}
		for i, it := range b.items {
			from, ok := on.from[it.hash]
			if ok && (i == 0 || keep[i] && from != on.from[b.items[i-1].hash]) {
				links[k] = append(links[k], to(i, from, false))
			} else if from, ok := rel.from[it.hash]; ok && i == 0 { // 相手の線の始まりより前で、幹から分かれた
				links[k] = append(links[k], Link{Node: i, Lane: -1, To: from})
			}
			if m := into(i); m >= 0 && keep[i] {
				links[k] = append(links[k], to(i, m, true))
			}
		}
		for _, l := range links[k] {
			if l.Lane < 0 {
				reach(l.To)
			}
		}
		keeps[k] = keep
	}

	// 幹
	start = min(start, len(chain)-1)
	not := []string{}
	if start+1 < len(chain) {
		not = append(not, "--not", chain[start+1])
	}
	items, err := chainItems(dir, tip, not, func(h string) bool { return local[h] })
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
	for _, ls := range links {
		for _, l := range ls {
			if l.Lane < 0 {
				keep[last-l.To] = true
			} else {
				keeps[l.Lane][l.To] = true
			}
		}
	}
	for i := range graphBranch {
		if split > 0 {
			keep[last-split-i] = true
		}
	}
	nodes, where := foldItems(items, keep, refs)

	// 上から main、今のブランチ、ほか。今のブランチから分かれたものは下へ出るので、main の線と重ならない
	at := 0    // 幹の線の番号
	begin := 0 // 幹の線に入れた点の、nodes での始まり
	if tip != "HEAD" {
		out.Lanes = append(out.Lanes, Lane{Name: base, Kind: "origin", Nodes: nodes, Links: []Link{}})
	} else {
		head := Lane{Name: name, Kind: "head", Nodes: nodes, Links: []Link{}}
		switch {
		case split > 0:
			at, begin = 1, where[last-split]+1
			out.Lanes = append(out.Lanes, Lane{Name: base, Kind: "origin", Nodes: nodes[:begin:begin], Links: []Link{}})
			head.Nodes, head.Links = nodes[begin:], []Link{{Node: 0, Lane: 0, To: begin - 1}}
		case len(branches) > 0 && branches[0].name == base:
			at = 1
			out.Lanes = append(out.Lanes, Lane{}) // 下で入れる
		}
		out.Lanes = append(out.Lanes, head)
	}
	folded, places := make([][]Node, len(branches)), make([][]int, len(branches))
	lanes := make([]int, len(branches)) // Lanes の何番目に入れるか
	next := len(out.Lanes)
	for k, b := range branches {
		folded[k], places[k] = foldItems(b.items, keeps[k], refs)
		if b.name != base {
			lanes[k] = next
			next++
		}
	}
	for k, b := range branches {
		nodes := folded[k]
		for i, l := range links[k] {
			l.Node = places[k][l.Node]
			if l.Lane >= 0 {
				l.Lane, l.To = lanes[l.Lane], places[l.Lane][l.To]
			} else if l.Lane, l.To = at, where[last-l.To]-begin; l.To < 0 { // 分ける前の、main の線のほう
				l.Lane, l.To = 0, l.To+begin
			}
			links[k][i] = l
		}
		lane := Lane{Name: b.name, Kind: b.kind, Nodes: nodes, Links: links[k]}
		if b.name == base {
			out.Lanes[0] = lane
		} else {
			out.Lanes = append(out.Lanes, lane)
		}
	}
	if err := nameTags(dir, out.Lanes); err != nil {
		return nil, err
	}
	return out, fillCommits(dir, out.Lanes)
}

// firstParents は ref から最初の親をたどったコミット(新しい順)と、その番号。
func firstParents(dir, ref string) ([]string, map[string]int, error) {
	s, err := gitRaw(dir, "rev-list", "--first-parent", ref)
	if err != nil {
		return nil, nil, err
	}
	chain := strings.Fields(s)
	index := make(map[string]int, len(chain))
	for i, h := range chain {
		index[h] = i
	}
	return chain, index, nil
}

// relation は、コミットと幹との関係。値は chain の番号(0 が先頭)で、無ければキーが無い。
type relation struct {
	first map[string]string // 最初の親
	from  map[string]int    // そのコミットに入っている、線の上の一番新しいコミット
	into  map[string]int    // そのコミットを初めて取り込んだ、線の上のコミット
}

func relate(dir string, index map[string]int, heads []string) (*relation, error) {
	s, err := gitRaw(dir, append([]string{"rev-list", "--topo-order", "--parents"}, heads...)...)
	if err != nil {
		return nil, err
	}
	r := &relation{map[string]string{}, map[string]int{}, map[string]int{}}
	var all [][]string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		f := strings.Fields(l)
		all = append(all, f)
		if len(f) > 1 {
			r.first[f[0]] = f[1]
		}
	}
	for _, f := range all { // 子が先
		if i, ok := index[f[0]]; ok {
			r.into[f[0]] = i
		}
		m, ok := r.into[f[0]]
		for _, p := range f[1:] {
			if old, had := r.into[p]; ok && (!had || m > old) {
				r.into[p] = m
			}
		}
	}
	for _, f := range slices.Backward(all) { // 親が先
		if i, ok := index[f[0]]; ok {
			r.from[f[0]] = i
			continue
		}
		for _, p := range f[1:] {
			if m, ok := r.from[p]; ok {
				if old, had := r.from[f[0]]; !had || m < old {
					r.from[f[0]] = m
				}
			}
		}
	}
	return r, nil
}

// graphRefs は点に付ける名前。コミットの完全なハッシュ → 名前。
// ブランチの名前は origin との差に関わるものだけにする。タグは addTag と nameTags で足す。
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
	tags, err := newestTags(dir, 1, filter...)
	if len(tags) == 0 {
		return "", err
	}
	return tags[0], err
}

// newestTags は filter に当てはまるタグを、新しいほうから n 個。同じコミットのタグは1つに数える。
func newestTags(dir string, n int, filter ...string) (tags []string, err error) {
	s, err := gitRaw(dir, append([]string{"tag", "--sort=-version:refname", "--sort=-creatordate"}, filter...)...)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, tag := range strings.Fields(s) {
		if len(tags) == n {
			break
		}
		h, err := commitOf(dir, "refs/tags/"+tag)
		if err != nil {
			return nil, err
		}
		if !seen[h] {
			seen[h] = true
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

// addTag は、tag のコミットに付いているタグを全部、refs に入れる。
func addTag(dir, tag string, refs map[string][]string) error {
	if tag == "" {
		return nil
	}
	h, err := commitOf(dir, "refs/tags/"+tag)
	if err != nil {
		return err
	}
	return addTagAt(dir, tag, h, refs)
}

// addTagAt は、tag と、同じコミットに付いているタグを、at の点の名前に入れる。
func addTagAt(dir, tag, at string, refs map[string][]string) error {
	if slices.Contains(refs[at], tag) {
		return nil
	}
	s, err := gitRaw(dir, "tag", "--points-at", "refs/tags/"+tag+"^{commit}", "--sort=-version:refname")
	refs[at] = append(refs[at], strings.Fields(s)...)
	return err
}

// nameTags は、点にしたコミット(まとめた点の中身も)に付いているタグを、全部その点の名前に足す。
// addTag で選ぶのは、さかのぼる所や線を決めるためのタグだけなので、ほかのタグの点が名前の無いまま残る。
func nameTags(dir string, lanes []Lane) error {
	s, err := gitRaw(dir, "for-each-ref", "--sort=-version:refname", "--format=%(objectname) %(*objectname) %(refname:lstrip=2)", "refs/tags")
	if err != nil {
		return err
	}
	tags := map[string][]string{}
	for _, l := range strings.Split(s, "\n") {
		if f := strings.Fields(l); len(f) > 1 { // 注釈付きのタグは、タグ自身とコミットの2つのハッシュが出る
			tags[f[len(f)-2]] = append(tags[f[len(f)-2]], f[len(f)-1])
		}
	}
	eachNode(lanes, func(n *Node) {
		for _, tag := range tags[n.Hash] {
			if !slices.Contains(n.Refs, tag) {
				n.Refs = append(slices.Clip(n.Refs), tag)
			}
		}
	})
	return nil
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
				it := items[i]
				n.Commits += it.commits
				where[i] = len(nodes)
				if j-i <= graphInner {
					n.Inner = append(n.Inner, Node{Hash: it.hash, Commits: it.commits, Local: it.local, Refs: []string{}})
				}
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
	var hashes strings.Builder
	eachNode(lanes, func(n *Node) {
		if n.Hash != "" {
			hashes.WriteString(n.Hash + "\n")
		}
	})
	s, err := gitInput(dir, hashes.String(), "log", "--no-walk=unsorted", "--stdin", "--format=%H%x00%h%x00%ct%x00%s")
	if err != nil {
		return err
	}
	found := map[string]Commit{}
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if h, rest, ok := strings.Cut(l, "\x00"); ok {
			found[h] = parseCommit(rest)
		}
	}
	eachNode(lanes, func(n *Node) {
		if c, ok := found[n.Hash]; ok {
			n.Commit = &c
		}
	})
	return nil
}
