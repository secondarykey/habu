package status

// まだ登録していないフォルダを探す。登録したものしか一覧に出ないので、作ったまま忘れているものに気づけるようにする。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// Found は、まだ登録していないリポジトリ。
type Found struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	Cat  string `json:"category"` // グループの案。無ければ空
}

// Unregistered は apps の近くにある、まだ登録していないリポジトリを返す。
// 近くとは、登録したアプリの中と、登録したアプリが2つ以上並ぶフォルダの直下
// (1つだけだと、ドキュメントのフォルダのような関係ない所まで見てしまう)。apps には登録したものを全部渡すこと。
func Unregistered(apps []*App) []Found {
	listed := map[string]bool{}
	siblings := map[string]int{}
	var projects []Project
	for _, a := range apps {
		listed[dirKey(a.Dir)] = true
		siblings[filepath.Dir(a.Dir)]++
		projects = append(projects, Project{Cat: a.Cat, Dir: a.Dir})
	}
	out := []Found{}
	add := func(dir string) {
		if k := dirKey(dir); !listed[k] {
			listed[k] = true
			out = append(out, Found{Dir: dir, Name: filepath.Base(dir), Cat: guessCat(projects, dir)})
		}
	}
	for _, a := range apps {
		for _, dir := range a.repos {
			add(dir)
		}
	}
	for parent, n := range siblings {
		if n < 2 {
			continue
		}
		for _, dir := range subDirs(parent) {
			if isRepo(dir) && !isWorktree(dir) {
				add(dir)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// subDirs は dir の直下の、アプリになりそうなフォルダ。
func subDirs(dir string) (out []string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if sub := filepath.Join(dir, e.Name()); e.IsDir() && !skipNested(e.Name()) && !isLink(sub) {
			out = append(out, sub)
		}
	}
	return
}

// guessCat は dir を入れるグループの案。同じフォルダに並ぶアプリに一番多いもの → dir を中に持つ一番近いアプリのもの。
func guessCat(projects []Project, dir string) string {
	n := map[string]int{}
	best, near, nearDir := "", "", ""
	for _, p := range projects {
		if dirKey(filepath.Dir(p.Dir)) == dirKey(filepath.Dir(dir)) {
			if n[p.Cat]++; best == "" || n[p.Cat] > n[best] {
				best = p.Cat
			}
		}
		if rel, err := filepath.Rel(p.Dir, dir); err == nil && filepath.IsLocal(rel) && len(p.Dir) > len(nearDir) {
			near, nearDir = p.Cat, p.Dir
		}
	}
	if best != "" {
		return best
	}
	return near
}

// Folder は、登録するために選んだフォルダを調べたもの。
type Folder struct {
	Dir   string       `json:"dir"`
	Cat   string       `json:"category"` // グループの案。無ければ空
	Items []FolderItem `json:"items"`    // 選んだフォルダ自身と、その中のフォルダ
}

// FolderItem は登録できるフォルダ1つ。
type FolderItem struct {
	Dir        string `json:"dir"`
	Name       string `json:"name"`       // 名前の案
	Repo       bool   `json:"repo"`       // Git のリポジトリか
	Pick       bool   `json:"pick"`       // 初めから選んでおくか
	Registered string `json:"registered"` // もう登録してあれば、その ID
}

// InspectFolder は dir と、その中で登録できるフォルダを返す。
//
// dir がリポジトリなら、中にある別のリポジトリ。そうでなければ直下のフォルダ。
// 直下にリポジトリが並ぶ置き場なら中のリポジトリを、そうでなければ dir 自身を、初めから選んでおく。
func InspectFolder(data, dir string) (*Folder, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf(lang.T("パスはドライブから書いてください: %s", "Use an absolute path: %s"), dir)
	}
	if dir = filepath.Clean(dir); !isDir(dir) {
		return nil, fmt.Errorf(lang.T("フォルダが見つかりません: %s", "Folder not found: %s"), dir)
	}
	projects, err := ReadProjects(data)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, p := range projects {
		ids[dirKey(p.Dir)] = p.ID()
	}
	item := func(dir string) FolderItem {
		return FolderItem{Dir: dir, Name: strings.TrimPrefix(filepath.Base(dir), "#"), Repo: isRepo(dir), Registered: ids[dirKey(dir)]}
	}
	subs := findNested(dir)
	if !isRepo(dir) {
		subs = subDirs(dir)
	}
	f := &Folder{Dir: dir}
	yard := false // 直下にリポジトリが並ぶ置き場か
	for _, sub := range subs {
		x := item(sub)
		x.Pick = x.Repo && x.Registered == "" && !isRepo(dir)
		yard = yard || x.Repo && !isRepo(dir)
		f.Items = append(f.Items, x)
	}
	if yard {
		if f.Cat = guessCat(projects, f.Items[0].Dir); f.Cat == "" {
			f.Cat = filepath.Base(dir)
		}
	} else {
		f.Cat = guessCat(projects, dir)
	}
	if filepath.Dir(dir) != dir { // ドライブそのものには名前が無い
		self := item(dir)
		self.Pick = !yard && self.Registered == ""
		f.Items = append([]FolderItem{self}, f.Items...)
	}
	return f, nil
}
