package status

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/secondarykey/habu/lang"
)

// 「仕組み」: アプリが自分の版をどこで持っているか・どうビルドするか・.github に何があるか。使っている技術もここで調べる。

type VerSrc struct {
	Path  string `json:"path"` // アプリのフォルダからの相対(/ 区切り)
	Value string `json:"value"`
}

type SetupInfo struct {
	Versions []VerSrc `json:"versions"`  // 版の置き場。version ファイルがあればそれだけ、無ければほかの置き場
	Sync     []string `json:"sync"`      // 版を書き写す道具(_cmd/version.go・versionup.py)
	Tag      string   `json:"tag"`       // 最新のタグ(HEAD から辿れるもの)
	Build    []string `json:"build"`     // ビルドの手段
	Workflow []string `json:"workflows"` // .github/workflows の名前
	GHVars   bool     `json:"variables"` // .github/variables がある
	GHOther  int      `json:"others"`    // .github のそのほかのファイル数
}

var (
	semverRe    = regexp.MustCompile(`^v?\d+(\.\d+)+`)
	jsonVerRe   = regexp.MustCompile(`"(?:version|productVersion)"\s*:\s*"([^"]+)"`)
	yamlVerRe   = regexp.MustCompile(`(?m)^\s+version:\s*["']?([^"'\s#]+)`) // build/config.yml の info.version(先頭の version: '3' は字下げが無いので拾わない)
	tomlVerRe   = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)
	blInfoRe    = regexp.MustCompile(`"version"\s*:\s*\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
	npmBuildRe  = regexp.MustCompile(`"scripts"\s*:\s*\{[^}]*"build"\s*:`)
	setupSkip   = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "bin": true, ".claude": true, "testdata": true, "__pycache__": true}
	scriptExts  = map[string]bool{".bat": true, ".cmd": true, ".ps1": true, ".sh": true}
	scriptSkips = map[string]bool{"gradlew.bat": true, "gradlew": true}
)

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// detectSetup は1つのアプリの仕組みを調べる。nested のフォルダ(中にある別のアプリ)は、そのアプリの行で見るので飛ばす。
func detectSetup(dir string, hasGit bool, nested func(string) bool) *SetupInfo {
	s := &SetupInfo{}
	var others []VerSrc // version ファイルが無いときに使う置き場
	bl := 0             // bl_info を持つ .py の数
	inBlInfo := lang.T(" の bl_info", " (bl_info)")
	seenBuild := map[string]bool{}
	addBuild := func(x string) {
		if !seenBuild[x] {
			seenBuild[x] = true
			s.Build = append(s.Build, x)
		}
	}
	base := strings.Count(dir, string(filepath.Separator))

	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		depth := strings.Count(p, string(filepath.Separator)) - base
		if d.IsDir() {
			if p == dir {
				return nil
			}
			if setupSkip[d.Name()] || strings.HasPrefix(d.Name(), ".") || depth > 3 || nested(p) {
				return filepath.SkipDir
			}
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, dir+string(filepath.Separator)))
		parent := filepath.Base(filepath.Dir(p))
		inBuild := strings.HasPrefix(rel, "build/") || strings.Contains(rel, "/build/")
		name := d.Name()
		read := func() string {
			b, err := os.ReadFile(p)
			if err != nil {
				return ""
			}
			return string(b)
		}
		switch {
		case name == "version" || name == "VERSION" || name == "VERSION.txt":
			if v := strings.TrimSpace(strings.SplitN(read(), "\n", 2)[0]); semverRe.MatchString(v) {
				s.Versions = append(s.Versions, VerSrc{rel, v})
			}
		case name == "version.go" && parent == "_cmd":
			s.Sync = append(s.Sync, rel)
		case name == "versionup.py":
			s.Sync = append(s.Sync, rel)
		case name == "config.yml" && parent == "build":
			if m := yamlVerRe.FindStringSubmatch(read()); m != nil {
				others = append(others, VerSrc{rel, m[1]})
			}
		case name == "wails.json":
			if m := jsonVerRe.FindStringSubmatch(read()); m != nil {
				others = append(others, VerSrc{rel, m[1]})
			}
		case name == "package.json":
			t := read()
			if m := jsonVerRe.FindStringSubmatch(t); m != nil {
				others = append(others, VerSrc{rel, m[1]})
			}
			if npmBuildRe.MatchString(t) {
				addBuild("npm")
			}
		case name == "manifest.json":
			if t := read(); strings.Contains(t, `"manifest_version"`) {
				if m := jsonVerRe.FindStringSubmatch(t); m != nil {
					others = append(others, VerSrc{rel, m[1]})
				}
			}
		case name == "blender_manifest.toml":
			if m := tomlVerRe.FindStringSubmatch(read()); m != nil {
				others = append(others, VerSrc{rel, m[1]})
			}
		case strings.HasSuffix(name, ".py") && depth <= 2:
			if t := read(); strings.Contains(t, "bl_info") && blInfoRe.MatchString(t) {
				bl++
				if bl == 1 {
					m := blInfoRe.FindStringSubmatch(t)
					others = append(others, VerSrc{rel + inBlInfo, m[1] + "." + m[2] + "." + m[3]})
				}
			}
		case name == "Taskfile.yml" || name == "Taskfile.yaml":
			if !inBuild {
				addBuild("Taskfile")
			}
		case strings.HasPrefix(name, "Taskfile.local"):
			addBuild("Taskfile.local")
		case name == "Makefile":
			addBuild("Makefile")
		case strings.HasPrefix(name, ".goreleaser"):
			addBuild("GoReleaser")
		case name == "app.yaml":
			addBuild("app.yaml(GAE)")
		case scriptExts[strings.ToLower(filepath.Ext(name))] && !inBuild && !scriptSkips[name] && !strings.HasPrefix(rel, ".github/"):
			addBuild(name)
		}
		return nil
	})

	rank := map[string]int{"Taskfile": 1, "Taskfile.local": 2, "Makefile": 3, "GoReleaser": 4, "npm": 5, "app.yaml(GAE)": 6}
	sort.SliceStable(s.Build, func(i, j int) bool {
		ri, rj := rank[s.Build[i]], rank[s.Build[j]]
		if ri == 0 {
			ri = 99
		}
		if rj == 0 {
			rj = 99
		}
		return ri < rj
	})

	if len(s.Versions) == 0 {
		s.Versions = others
		if bl > 1 {
			// アドオンの置き場など。1つ目だけ見せて数を添える
			for i := range s.Versions {
				if strings.HasSuffix(s.Versions[i].Path, inBlInfo) {
					s.Versions[i] = VerSrc{fmt.Sprintf(lang.T("bl_info(%d 個)", "bl_info (%d files)"), bl), lang.T("各自", "varies")}
				}
			}
		}
	}

	if hasGit {
		s.Tag, _ = git(dir, "describe", "--tags", "--abbrev=0")
	}

	gh := filepath.Join(dir, ".github")
	if entries, err := os.ReadDir(filepath.Join(gh, "workflows")); err == nil {
		for _, e := range entries {
			if n := e.Name(); !e.IsDir() && (strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml")) {
				s.Workflow = append(s.Workflow, strings.TrimSuffix(strings.TrimSuffix(n, ".yml"), ".yaml"))
			}
		}
	}
	filepath.WalkDir(gh, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		switch rel := filepath.ToSlash(strings.TrimPrefix(p, gh+string(filepath.Separator))); {
		case rel == "variables":
			s.GHVars = true
		case strings.HasPrefix(rel, "workflows/"):
		default:
			s.GHOther++
		}
		return nil
	})
	return s
}

func detectTech(dir string, nested func(string) bool) []string {
	has := map[string]bool{}
	chrome, skill := lang.T("Chrome拡張", "Chrome extension"), lang.T("スキル", "Skill")
	base := strings.Count(dir, string(filepath.Separator))
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (skipDirs[d.Name()] || nested(p) || strings.HasPrefix(d.Name(), ".") || strings.Count(p, string(filepath.Separator))-base > 3) {
				return filepath.SkipDir
			}
			return nil
		}
		switch name := d.Name(); {
		case name == "go.mod":
			has["Go"] = true
			if b, err := os.ReadFile(p); err == nil {
				s := string(b)
				if strings.Contains(s, "wailsapp/wails/v3") {
					has["Wails3"] = true
				} else if strings.Contains(s, "wailsapp/wails/v2") {
					has["Wails2"] = true
				}
			}
		case name == "package.json":
			has["JS"] = true
			if b, err := os.ReadFile(p); err == nil {
				s := string(b)
				if strings.Contains(s, `"react"`) {
					has["React"] = true
				}
				if strings.Contains(s, `"vue"`) {
					has["Vue"] = true
				}
			}
		case name == "Cargo.toml":
			has["Rust"] = true
		case name == "pyproject.toml" || name == "requirements.txt":
			has["Python"] = true
		case name == "app.yaml":
			has["GAE"] = true
		case name == "SKILL.md":
			// スキルの置き場そのもの(<スキル>/SKILL.md)だけ。アプリの中の _docs/skills などは数えない
			if strings.Count(p, string(filepath.Separator))-base <= 2 {
				has[skill] = true
			}
		case name == "blender_manifest.toml":
			has["Blender"] = true
		case name == "manifest.json":
			if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), `"manifest_version"`) {
				has[chrome] = true
			}
		case strings.HasSuffix(name, ".csproj"):
			has["C#"] = true
		}
		return nil
	})
	if has["React"] || has["Vue"] {
		delete(has, "JS")
	}
	order := []string{"Go", "Wails3", "Wails2", "React", "Vue", "JS", "Python", "Rust", "C#", "GAE", "Blender", chrome, skill}
	var out []string
	for _, k := range order {
		if has[k] {
			out = append(out, k)
		}
	}
	return out
}
