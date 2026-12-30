package status

// TODO.md だけをコミットする。ほかの変更は、ステージしてあるものも、そのまま残す。push はしない。

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
)

// CommitTodo は file(TODO.md)だけを、message(空なら決まった文)で今のブランチにコミットし、そのコミットの短いハッシュを返す。まだ Git に入れていなければ、入れる。
func CommitTodo(file, message string) (string, error) {
	dir, name := filepath.Split(file)
	if err := canCommit(dir, name); err != nil {
		return "", err
	}
	added, note := addTodo(file)
	if note != "" {
		return "", errors.New(note)
	}
	if strings.TrimSpace(message) == "" {
		message = lang.T("docs: TODOの更新", "docs: update TODO.md") // 画面の text.ts の commitMessageDefault と同じ
	}
	hash, err := commitTodo(dir, name, message)
	if err != nil && added {
		if e := unaddTodo(file); e != nil {
			log.Warn("コミットできなかった TODO.md の git add を取り消せません", "file", file, "err", e)
		}
	}
	return hash, err
}

// canCommit は、コミットすると困る途中の状態なら、その理由を返す。
func canCommit(dir, name string) error {
	if _, err := git(dir, "symbolic-ref", "-q", "HEAD"); err != nil {
		if _, err := git(dir, "rev-parse", "--git-dir"); err != nil {
			return errors.New(gitMessage(err))
		}
		return errors.New(lang.T("ブランチに居ない(detached HEAD)ので、コミットしませんでした", "Not committed because no branch is checked out (detached HEAD)"))
	}
	// 途中でコミットすると、git が断るか、途中だったことを忘れる(revert)
	for _, ref := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		if _, err := git(dir, "rev-parse", "--verify", "-q", ref); err == nil {
			return errors.New(lang.T("マージなどの途中なので、コミットしませんでした", "Not committed because a merge, cherry-pick or revert is in progress"))
		}
	}
	if s, err := git(dir, "ls-files", "-u", "--", ":(icase)"+name); err != nil {
		return errors.New(gitMessage(err))
	} else if s != "" {
		return fmt.Errorf(lang.T("%s が衝突したままなので、コミットしませんでした", "Not committed because %s still has conflicts"), name)
	}
	return nil
}

func commitTodo(dir, name, message string) (string, error) {
	// Windows では、Git に入っている名前と大文字小文字が違うことがある
	s, err := git(dir, "ls-files", "--", ":(icase)"+name)
	if err != nil {
		return "", errors.New(gitMessage(err))
	}
	if in := strings.Fields(s); len(in) > 0 && !slices.Contains(in, name) {
		name = in[0]
	}
	// まだコミットが1つも無ければ、比べられずに失敗するので、そのまま進む
	if _, err := git(dir, "diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD", "--", name); err == nil {
		return "", fmt.Errorf(lang.T("%s に、コミットしていない変更はありません", "%s has no uncommitted changes"), name)
	}
	if _, err := gitRaw(dir, "commit", "-q", "--only", "-m", message, "--", name); err != nil {
		return "", err
	}
	return git(dir, "rev-parse", "--short", "HEAD")
}
