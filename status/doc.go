package status

// アプリの中の Markdown(README など)と、そこに出る画像を読む。画面で開いたときだけ読む。
//
// 何を読むかは Markdown に書いてあるリンクで決まるので、アプリのフォルダの外は読まない(リンクで外へ出るものも)。

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/secondarykey/habu/lang"
)

// Doc は Markdown のファイル1つ。
type Doc struct {
	Path string `json:"path"` // アプリのフォルダからの相対(/ 区切り)
	Text string `json:"text"`
}

const docLimit = 1 << 20 // これより大きい Markdown は読まない

// imageTypes は画面に出す画像。
var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".svg": "image/svg+xml", ".bmp": "image/bmp", ".ico": "image/x-icon",
}

// readmeOf は dir の README.md の、実際の名前。無ければ空。
func readmeOf(dir string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.EqualFold(e.Name(), "README.md") && !e.IsDir() {
			return e.Name()
		}
	}
	return ""
}

// ReadDoc は dir の中の Markdown を読む。
func ReadDoc(dir, name string) (*Doc, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
	default:
		return nil, fmt.Errorf(lang.T("Markdown ではありません: %s", "Not a Markdown file: %s"), name)
	}
	f, fi, err := openIn(dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi.Size() > docLimit {
		return nil, fmt.Errorf(lang.T("大きいファイルなので、中身は出しません: %s", "This file is too large to show: %s"), name)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(b) {
		return nil, fmt.Errorf(lang.T("UTF-8 ではないので読めません: %s", "Could not read %s because it is not UTF-8"), name)
	}
	return &Doc{Path: name, Text: strings.TrimPrefix(string(b), "\ufeff")}, nil
}

// Image は OpenImage で開いた画像。使い終わったら Close する。
type Image struct {
	*os.File
	Type string // image/png など
	Time time.Time
}

// OpenImage は dir の中の画像を開く。
func OpenImage(dir, name string) (*Image, error) {
	t := imageTypes[strings.ToLower(path.Ext(name))]
	if t == "" {
		return nil, fmt.Errorf(lang.T("画像ではありません: %s", "Not an image: %s"), name)
	}
	f, fi, err := openIn(dir, name)
	if err != nil {
		return nil, err
	}
	return &Image{f, t, fi.ModTime()}, nil
}

// FindIn は dir の中の name の場所と、それがフォルダかを返す。
func FindIn(dir, name string) (file string, isDir bool, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", false, err
	}
	defer root.Close()
	fi, err := root.Stat(filepath.FromSlash(name))
	if err != nil {
		return "", false, openError(name, err)
	}
	return filepath.Join(dir, filepath.FromSlash(name)), fi.IsDir(), nil
}

func openIn(dir, name string) (*os.File, fs.FileInfo, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	name = filepath.FromSlash(name)
	// 開くだけで待たされるもの(名前付きパイプなど)があるので、先に見る
	fi, err := root.Stat(name)
	if err != nil {
		return nil, nil, openError(name, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, fmt.Errorf(lang.T("ふつうのファイルではありません: %s", "Not a regular file: %s"), name)
	}
	f, err := root.Open(name)
	return f, fi, err
}

func openError(name string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf(lang.T("ファイルがありません: %s", "File not found: %s"), name)
	}
	return fmt.Errorf(lang.T("開けませんでした: %w", "Could not open: %w"), err)
}
