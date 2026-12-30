package status

// 新しく作った TODO.md を、Git に入れ忘れないように git add する。コミットするのは todocommit.go。

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// addTodo は、新しく作った file だけを git add する。add できなければ、その理由を note で返す(file はそのまま使える)。
func addTodo(file string) (added bool, note string) {
	dir, name := filepath.Split(file)
	if s, err := git(dir, "rev-parse", "--is-inside-work-tree"); err == nil && s != "true" || err != nil && strings.Contains(gitMessage(err), "not a git repository") {
		return false, lang.T("Git のリポジトリではないので、git add はしていません", "This is not a Git repository, so it was not added to Git")
	} else if err != nil {
		return false, addFailed(err)
	}
	// 消してあっただけで、もう Git に入っているなら、することは無い。Windows では大文字小文字が違っても同じファイル
	if s, err := git(dir, "ls-files", "--", ":(icase)"+name); err != nil {
		return false, addFailed(err)
	} else if s != "" {
		return false, ""
	}
	if _, err := git(dir, "add", "--", name); err != nil {
		if _, e := git(dir, "check-ignore", "-q", "--", name); e == nil {
			return false, lang.T("Git が無視する設定なので、git add はしていません", "Git is set to ignore it, so it was not added to Git")
		}
		return false, addFailed(err)
	}
	return true, ""
}

func addFailed(err error) string {
	return lang.T("git add できませんでした: ", "Could not add it to Git: ") + gitMessage(err)
}

// unaddTodo は addTodo を取り消す。そのあとでコミットしてあれば、何もしない。
func unaddTodo(file string) error {
	dir, name := filepath.Split(file)
	if _, err := git(dir, "rev-parse", "--verify", "-q", "HEAD:./"+name); err == nil {
		return nil
	}
	// 中身がほかで変わっていれば、git が断る
	if _, err := git(dir, "rm", "--cached", "-q", "--ignore-unmatch", "--", name); err != nil {
		return errors.New(lang.T("git add を取り消せませんでした: ", "Could not undo adding it to Git: ") + gitMessage(err))
	}
	return nil
}

// gitMessage は git が出したエラーの文。
func gitMessage(err error) string {
	var e *exec.ExitError
	if errors.As(err, &e) {
		if s := strings.TrimSpace(string(e.Stderr)); s != "" {
			return s
		}
	}
	return err.Error()
}
