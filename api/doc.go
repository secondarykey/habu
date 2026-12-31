package api

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
	"github.com/secondarykey/habu/status"
)

// ImageRoute は、アプリの中の画像を画面に出すときの場所。?app=<AppStatus.Name>&path=<アプリのフォルダからの相対> を付ける。
const ImageRoute = "/repo-image"

// Doc は app の中の Markdown を読む。path はアプリのフォルダからの相対。
func (a *App) Doc(app, path string) (*status.Doc, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	return status.ReadDoc(s.Dir, path)
}

// Docs は app の中の Markdown を探し、アプリのフォルダからの相対で返す。
func (a *App) Docs(app string) ([]string, error) {
	s, err := a.find(app)
	if err != nil {
		return nil, err
	}
	return status.FindDocs(s.Dir)
}

// OpenDoc は app の中の Markdown を、別のウィンドウで開く。
func (a *App) OpenDoc(app, path string) error {
	if _, err := a.Doc(app, path); err != nil { // 読めないものは、空のウィンドウを出さずに知らせる
		return err
	}
	a.opt.OpenDoc(app, path)
	return nil
}

// OpenFile は、Markdown からリンクしてある app の中のファイルを VS Code で、フォルダをエクスプローラーで開く。
// 関連付けられたアプリでは開かない。リンクを押しただけで、プログラムが動くことがあるため。
func (a *App) OpenFile(app, path string) error {
	s, err := a.find(app)
	if err != nil {
		return err
	}
	file, dir, err := status.FindIn(s.Dir, path)
	if err != nil {
		return err
	}
	if dir {
		return a.opt.Open(file + string(filepath.Separator)) // 最後の区切りが無いと、同じ名前の .exe が動くことがある
	}
	return a.opt.Open(codeURL(file))
}

// OpenURL は、Markdown に書いてある Web のリンクを開く。ほかのアプリを動かすリンク(file: など)は開かない。
func (a *App) OpenURL(link string) error {
	u, err := url.Parse(link)
	if err != nil || !(u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") || u.Scheme == "mailto") {
		return fmt.Errorf(lang.T("開けないリンクです: %s", "This link can't be opened: %s"), link)
	}
	return a.opt.Open(u.String())
}

// ServeHTTP は ImageRoute の画像を返す。画面からは呼べない(Wails が除く)。
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s, err := a.find(q.Get("app"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	m, err := status.OpenImage(s.Dir, q.Get("path"))
	if err != nil {
		log.Debug("画像を出せません", "name", s.Name, "path", q.Get("path"), "err", err)
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer m.Close()
	h := w.Header()
	h.Set("Content-Type", m.Type)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:") // SVG の中のスクリプトを動かさない
	h.Set("Cache-Control", "no-cache")                                                                        // 直した画像が、すぐに出るように
	http.ServeContent(w, r, "", m.Time, m)
}
