package status

import (
	"regexp"
	"sort"
	"strings"

	"github.com/secondarykey/habu/log"
)

// 1つのリポジトリの Git の状態を調べる。

func git(dir string, args ...string) (string, error) {
	cmd := gitCommand(append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	b, err := cmd.Output()
	if err != nil { // 無いものを尋ねただけのことも多い
		log.Debug("git が失敗しました", "dir", dir, "args", args, "err", err)
	}
	return strings.TrimSpace(string(b)), err
}

var ghRe = regexp.MustCompile(`github\.com[:/]+([^/\s]+)/([^/\s]+?)(?:\.git)?/*$`)

// Remote はリモート1つ。URL に書いてあるトークンやパスワードは入れない。
type Remote struct {
	Name string   `json:"name"`
	URL  string   `json:"url"`
	Push []string `json:"push"` // push 先。URL と同じなら空
}

var remoteRe = regexp.MustCompile(`^(\S+)\t(.+) \((fetch|push)\)`)

// remotes は dir のリモートを、origin を先頭に、あとは名前の順で返す。
func remotes(dir string) []Remote {
	out := []Remote{}
	s, _ := git(dir, "remote", "-v")
	for _, l := range strings.Split(s, "\n") {
		m := remoteRe.FindStringSubmatch(strings.TrimRight(l, "\r"))
		if m == nil {
			continue
		}
		if len(out) == 0 || out[len(out)-1].Name != m[1] {
			out = append(out, Remote{Name: m[1], Push: []string{}})
		}
		r, u := &out[len(out)-1], hideSecret(m[2])
		if m[3] == "fetch" {
			r.URL = u
		} else {
			r.Push = append(r.Push, u)
		}
	}
	for i := range out {
		if r := &out[i]; len(r.Push) == 1 && r.Push[0] == r.URL {
			r.Push = []string{}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name == "origin" && out[j].Name != "origin" })
	return out
}

var (
	httpUserRe = regexp.MustCompile(`(https?://)[^/\s]*@`)        // トークンを名前の所に書くこともあるので、名前ごと消す
	passwordRe = regexp.MustCompile(`(\w+://[^/:@\s]*):[^/\s]*@`) // ssh://git@… の git は残す
)

// hideSecret は s の中の URL から、トークンやパスワードを除く。
func hideSecret(s string) string {
	return passwordRe.ReplaceAllString(httpUserRe.ReplaceAllString(s, "$1"), "$1@")
}

// gitRemote は GitInfo のうち、リモートがどこかだけを調べる。
func gitRemote(dir string) (g GitInfo) {
	g.Git = true
	g.Remotes = remotes(dir)
	if len(g.Remotes) > 0 && g.Remotes[0].Name == "origin" {
		g.Remote = g.Remotes[0].URL
	}
	if m := ghRe.FindStringSubmatch(g.Remote); m != nil {
		g.GitHub = m[1] + "/" + m[2]
	}
	return
}

// gitState は Load で調べる分の、dir のリポジトリの状態を調べる。.git が無ければ Git=false のまま返す。
func gitState(dir string) (g GitInfo) {
	if !isRepo(dir) {
		return
	}
	g = gitRemote(dir)
	g.Last, _ = git(dir, "log", "-1", "--format=%cs")
	return
}
