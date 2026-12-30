package status

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/secondarykey/habu/lang"
)

// 登録したプロジェクト(projects.json)を読み書きする。ほかの所では、このファイルに触らない。

// Project は登録したプロジェクト1つ。状態から下は人が書くもので、habu が調べ直しても変わらない。
type Project struct {
	Cat     string `json:"category"` // グループ
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	State   string `json:"state,omitempty"`   // 状態(開発中・休止など)
	Summary string `json:"summary,omitempty"` // 概要
	Release string `json:"release,omitempty"` // 公開先
	Memo    string `json:"memo,omitempty"`    // メモ

	Favorite bool `json:"favorite,omitempty"` // お気に入り。SetFavorite で変える
}

// ID はプロジェクトを指す名前(Apps/shop)。グループが違えば、同じ名前のものがあってもよい。
func (p Project) ID() string { return p.Cat + "/" + p.Name }

// Title は、ID か AppStatus.Name を、画面に出す形(shop :Apps)にする。
func Title(id string) string {
	cat, name, ok := strings.Cut(id, "/") // どちらにも / は使えない
	if !ok {
		return id
	}
	return name + " :" + cat
}

// projectsVersion は projects.json の形の版。形を変えたら上げる。
const projectsVersion = 1

type projectsFile struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"` // グループが初めて出てきた順が、グループの並び順になる
}

// ReadProjects は、データのフォルダ data に登録したものを返す。まだファイルが無ければ空。
// 中身におかしい所があれば、まとめてエラーで返す。フォルダが見つからないのは、おかしいことにしない(Load が App.Missing にする)。
func ReadProjects(data string) ([]Project, error) {
	file := filepath.Join(data, ProjectsFile)
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f projectsFile
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &f); err != nil {
		return nil, fmt.Errorf(lang.T("%s を読めません: %w", "Could not read %s: %w"), file, err)
	}
	if f.Version != projectsVersion {
		return nil, fmt.Errorf(lang.T("%s は、この Habu では読めない版です(%d)", "%s uses a version this Habu cannot read (%d)"), file, f.Version)
	}
	var errs []error
	for i := range f.Projects {
		p, err := f.Projects[i].clean()
		if err == nil {
			err = clash(p, f.Projects[:i])
		}
		if err != nil {
			errs = append(errs, fmt.Errorf(lang.T("%s の %d 番目: %w", "%s, item %d: %w"), file, i+1, err))
			continue
		}
		f.Projects[i] = p
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return f.Projects, nil
}

// clean は前後の空白などを除いて、登録できる形にする。できなければエラー。
func (p Project) clean() (Project, error) {
	for _, s := range []*string{&p.Cat, &p.Name, &p.Dir, &p.State, &p.Summary, &p.Release, &p.Memo} {
		*s = strings.TrimSpace(*s)
	}
	switch {
	case p.Cat == "":
		return p, errors.New(lang.T("グループを書いてください", "Enter a group"))
	case p.Name == "":
		return p, errors.New(lang.T("名前を書いてください", "Enter a name"))
	case strings.ContainsAny(p.Cat+p.Name, "/\r\n"):
		return p, errors.New(lang.T("グループと名前に / と改行は使えません", "Groups and names cannot contain / or line breaks"))
	case !filepath.IsAbs(p.Dir):
		return p, fmt.Errorf(lang.T("パスはドライブから書いてください: %s", "Use an absolute path: %s"), p.Dir)
	}
	p.Dir = filepath.Clean(p.Dir)
	return p, nil
}

// clash は、p が登録済みの ps と一緒に登録できなければエラー。
func clash(p Project, ps []Project) error {
	for _, q := range ps {
		switch {
		case dirKey(p.Dir) == dirKey(q.Dir):
			return fmt.Errorf(lang.T("もう「%s」として登録してあります: %s", "Already added as “%s”: %s"), Title(q.ID()), p.Dir)
		case strings.EqualFold(p.ID(), q.ID()):
			return fmt.Errorf(lang.T("「%s」はもうあります: %s", "“%s” already exists: %s"), Title(q.ID()), q.Dir)
		}
	}
	return nil
}

// AddProjects は add を登録し、登録した形で返す。1つでも登録できなければ、何も書き換えない。
// 状態と概要が空なら、最後に動いた日と README から初めの値を入れる。
func AddProjects(data string, add []Project) (added []Project, err error) {
	var seeded []*Project
	for _, p := range add {
		seeded = append(seeded, &p)
	}
	each(seeded, seed)
	err = editProjects(data, func(ps []Project) ([]Project, error) {
		for _, p := range seeded {
			if !isDir(p.Dir) {
				return nil, noFolder(p.Dir)
			}
			var q Project
			if ps, q, err = insert(ps, *p, len(ps)); err != nil {
				return nil, err
			}
			added = append(added, q)
		}
		return ps, nil
	})
	return added, err
}

// EditProject は、id と dir で登録してあるものを next に変え、変えた形で返す。
func EditProject(data, id, dir string, next Project) (edited Project, err error) {
	err = editProjects(data, func(ps []Project) ([]Project, error) {
		i := find(ps, id, dir)
		if i < 0 {
			return nil, notFound(id)
		}
		if dirKey(next.Dir) != dirKey(dir) && !isDir(next.Dir) { // 前から見つからないフォルダのままなら、ほかの所は変えられる
			return nil, noFolder(next.Dir)
		}
		next.Favorite = ps[i].Favorite
		at := len(ps) - 1
		if strings.EqualFold(strings.TrimSpace(next.Cat), ps[i].Cat) {
			at = i // グループが同じなら、並びを変えない
		}
		ps, edited, err = insert(append(ps[:i:i], ps[i+1:]...), next, at)
		return ps, err
	})
	return edited, err
}

// SetFavorite は、id と dir で登録してあるものを、お気に入りにするか外す。
func SetFavorite(data, id, dir string, on bool) error {
	return editProjects(data, func(ps []Project) ([]Project, error) {
		i := find(ps, id, dir)
		if i < 0 {
			return nil, notFound(id)
		}
		ps[i].Favorite = on
		return ps, nil
	})
}

// RemoveProject は、id と dir で登録してあるものを外す。フォルダには触らない。
func RemoveProject(data, id, dir string) error {
	return editProjects(data, func(ps []Project) ([]Project, error) {
		i := find(ps, id, dir)
		if i < 0 {
			return nil, notFound(id)
		}
		return append(ps[:i:i], ps[i+1:]...), nil
	})
}

func find(ps []Project, id, dir string) int {
	for i, p := range ps {
		if p.ID() == id && dirKey(p.Dir) == dirKey(dir) {
			return i
		}
	}
	return -1
}

func notFound(id string) error {
	return fmt.Errorf(lang.T("「%s」は登録されていません。ほかで書き換えられたようなので、調べ直してください", "“%s” is not in the list. It may have been changed elsewhere, so refresh and try again"), id)
}

func noFolder(dir string) error {
	return fmt.Errorf(lang.T("フォルダが見つかりません: %s", "Folder not found: %s"), dir)
}

// insert は p を at 番目に入れ、入れた形も返す。
func insert(ps []Project, p Project, at int) ([]Project, Project, error) {
	p, err := p.clean()
	if err != nil {
		return nil, p, err
	}
	for _, q := range ps {
		if strings.EqualFold(p.Cat, q.Cat) {
			p.Cat = q.Cat // 大文字小文字だけ違うグループを2つ作らない
			break
		}
	}
	if err := clash(p, ps); err != nil {
		return nil, p, err
	}
	return append(ps[:at:at], append([]Project{p}, ps[at:]...)...), p, nil
}

func isDir(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

func editProjects(data string, edit func([]Project) ([]Project, error)) error {
	ps, err := ReadProjects(data) // おかしい所があるまま書くと、読めなかったものが消える。書かずに止める
	if err != nil {
		return err
	}
	if ps, err = edit(ps); err != nil {
		return err
	}
	return writeProjects(data, ps)
}

// writeProjects は projects.json を書く。前の中身は projects.json.bak に1つだけ残す。
func writeProjects(data string, ps []Project) error {
	if ps == nil {
		ps = []Project{}
	}
	b, err := json.MarshalIndent(projectsFile{projectsVersion, ps}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	file := filepath.Join(data, ProjectsFile)
	if old, err := os.ReadFile(file); err == nil {
		if err := replaceFile(file+".bak", old); err != nil {
			return err
		}
	}
	return replaceFile(file, append(b, '\n'))
}

// replaceFile は、途中で止まっても中身の欠けたファイルを残さないように、別名で書いてから置き換える。
func replaceFile(file string, b []byte) error {
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

const activeDays = 90 // 登録するとき、これより新しく動いていれば状態を「開発中」にする

// seed は、空のままの状態と概要に初めの値を入れる。
func seed(p *Project) {
	if p.State == "" {
		last := gitState(p.Dir).Last
		if last == "" {
			last = lastModified(p.Dir, func(string) bool { return false })
		}
		p.State = lang.T("休止", "Paused")
		if t, err := time.Parse("2006-01-02", last); err == nil && time.Since(t) < activeDays*24*time.Hour {
			p.State = lang.T("開発中", "Active")
		}
	}
	if p.Summary == "" && p.Dir != "" {
		p.Summary = readmeSummary(filepath.Join(p.Dir, "README.md"), filepath.Base(p.Dir))
	}
}
