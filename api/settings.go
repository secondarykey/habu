package api

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
)

// SettingsFile はデータのフォルダに置く、画面の設定。
const SettingsFile = "settings.json"

// System は、OS の設定に合わせること。
const System = "system"

// Settings は画面の設定。
type Settings struct {
	Language string   `json:"language"` // system / ja / en
	Theme    string   `json:"theme"`    // system / light / dark
	Openers  []Opener `json:"openers"`  // フォルダを開くボタン。ファイルでは、はじめの並びのままなら null

	CommitMessage string `json:"commitMessage"` // TODO.md をコミットするときのメッセージ。空なら、言語ごとに決まった文
}

// clean は、空や知らない値を System にする。使えない Openers は除いて、その理由を返す。
func (s Settings) clean() (Settings, error) {
	if !slices.Contains([]string{lang.Japanese, lang.English}, s.Language) {
		s.Language = System
	}
	if !slices.Contains([]string{"light", "dark"}, s.Theme) {
		s.Theme = System
	}
	s.CommitMessage = strings.TrimSpace(s.CommitMessage)
	var err error
	s.Openers, err = cleanOpeners(s.Openers)
	return s, err
}

func (a *App) settingsFile() string { return filepath.Join(a.opt.Data, SettingsFile) }

// loadSettings は設定を読む。無いか読めなければ、既定のままで動かす。
func (a *App) loadSettings() {
	var s Settings
	if err := readJSON(a.settingsFile(), &s); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("設定を読めないので、既定の設定で動かします", "err", err)
	}
	s, err := s.clean()
	if err != nil {
		log.Warn("使えない「開く」ボタンを除きました", "err", err)
	}
	a.useSettings(s)
}

func (a *App) useSettings(s Settings) {
	a.mu.Lock()
	a.settings = s
	a.mu.Unlock()
	lang.Set(a.language(s))
}

// language は、画面に出す言語(ja / en)。
func (a *App) language(s Settings) string {
	if s.Language != System {
		return s.Language
	}
	if a.opt.Language == "" {
		return lang.Japanese
	}
	return a.opt.Language
}

// Settings は今の設定を返す。
func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

// SaveSettings は設定を残して、今から使う。言語が変わると State のほかの文も変わるので、State を返す。
func (a *App) SaveSettings(s Settings) (*State, error) {
	a.edit.Lock()
	defer a.edit.Unlock()
	s, err := s.clean()
	if err != nil {
		return nil, err
	}
	saved := s
	if slices.Equal(s.Openers, defaultOpeners()) {
		saved.Openers = nil // あとの版で、はじめの並びが変わったら、それに合わせる
	}
	if err := writeJSON(a.settingsFile(), saved); err != nil {
		return nil, err
	}
	a.useSettings(s)
	log.Info("設定を変えました", "language", s.Language, "theme", s.Theme, "openers", len(s.Openers))
	if a.opt.OnSettings != nil {
		a.opt.OnSettings(s)
	}
	st := a.State()
	return &st, nil
}
