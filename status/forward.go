package status

// 今のブランチを、origin の既定のブランチまでそのまま(fast-forward で)進める。
// PR をマージしたあと、今のブランチがそのマージを取り込んでいないと、グラフが古い分かれ目までさかのぼって長くなる。

import (
	"fmt"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// Forward は、自分だけのコミットが無く、origin の既定のブランチまでそのまま進められる今のブランチ。
type Forward struct {
	Name     string `json:"name"`
	Upstream string `json:"upstream"` // origin の既定のブランチ
	Behind   int    `json:"behind"`   // Upstream にあって、今のブランチに無いコミットの数
	Merges   int    `json:"merges"`   // そのうちのマージの数
}

// scanForward は g.Forward を調べる。g.Branch を先に調べておくこと。base は defaultBranch で調べたもの。
func (g *GitStatus) scanForward(dir, base string) error {
	g.Forward = nil
	if base == "" || g.Branch == "" || !refExists(dir, "refs/heads/"+g.Branch) {
		return nil
	}
	f := &Forward{Name: g.Branch, Upstream: base}
	var ahead int
	var err error
	if f.Behind, ahead, err = behindAhead(dir, base, f.Name); err != nil || f.Behind == 0 || ahead > 0 {
		return err
	}
	if f.Merges, err = countCommits(dir, "--merges", "refs/remotes/"+base, "--not", "refs/heads/"+f.Name); err != nil {
		return err
	}
	g.Forward = f
	return nil
}

// behindAhead は、base(origin の既定のブランチ)にあって手元のブランチ name に無いコミットの数と、その逆を返す。
func behindAhead(dir, base, name string) (behind, ahead int, err error) {
	s, err := gitRaw(dir, "rev-list", "--left-right", "--count", "refs/remotes/"+base+"...refs/heads/"+name)
	if err == nil {
		_, err = fmt.Sscan(s, &behind, &ahead)
	}
	return
}

// UpdateCurrent は今のブランチ name を、origin の既定のブランチの、最後に取得した所まで進める。手元のファイルも変わる。origin からの取得も push もしない。
// 画面に出したあとで変わっているかもしれないので、進める直前に調べ直す。今のブランチが name でないか、そのまま進められなければ、進めない。
// 未コミットの変更は残す。進めると失われるときは git が断るので、何も変えずに、どのファイルかを返す。
// 返すのは、進めたもの(もう追い付いていれば nil)と、それまであったコミットの省略しないハッシュ。
func UpdateCurrent(dir, name string) (*Forward, string, error) {
	g := &GitStatus{}
	g.Branch, _ = git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if name == "" || g.Branch != name {
		return nil, "", fmt.Errorf(lang.T("今のブランチが %s ではなくなっているので、進めませんでした", "Nothing was changed because %s is no longer the current branch"), name)
	}
	base := defaultBranch(dir)
	if err := g.scanForward(dir, base); err != nil {
		return nil, "", err
	}
	f := g.Forward
	if f == nil {
		if base != "" {
			if behind, _, err := behindAhead(dir, base, name); err != nil || behind == 0 {
				return nil, "", err
			}
		}
		return nil, "", fmt.Errorf(lang.T("%s は、今は進められないので、そのままにしました", "%s was left as it is because it can't be updated now"), name)
	}
	from, err := commitOf(dir, "refs/heads/"+name)
	if err != nil {
		return nil, "", err
	}
	// 調べてから進めるまでに変わっても、git がもう一度確かめて断るように、reset や update-ref は使わない。
	// 無視しているファイルも、はじめの設定では黙って上書きされるので、断らせる。設定(branch.<名前>.mergeOptions など)で別の動きにもさせない
	_, err = gitRaw(dir, "merge", "--quiet", "--ff-only", "--no-squash", "--no-autostash", "--no-overwrite-ignore", "refs/remotes/"+base)
	if err != nil {
		if files := blocking(err); len(files) > 0 {
			return nil, "", fmt.Errorf(lang.T("コミットしていないファイルとぶつかるので、%s を進めませんでした: %s", "%s was left as it is because these uncommitted files are in the way: %s"), name, someFiles(files))
		}
		return nil, "", err
	}
	return f, from, nil
}

// blocking は git merge が断った理由のうち、ファイルの名前(タブで字下げした行)を返す。
func blocking(err error) (out []string) {
	for _, l := range strings.Split(err.Error(), "\n") {
		if f, ok := strings.CutPrefix(l, "\t"); ok {
			out = append(out, strings.TrimSpace(f))
		}
	}
	return
}

// someFiles は files のはじめのほうだけを1行に並べる。
func someFiles(files []string) string {
	const most = 5
	s := strings.Join(files[:min(len(files), most)], lang.T("、", ", "))
	if n := len(files) - most; n > 0 {
		s += fmt.Sprintf(lang.T(" ほか %d 件", " and %d more"), n)
	}
	return s
}
