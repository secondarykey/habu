package api

import (
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/secondarykey/habu/lang"
	"github.com/secondarykey/habu/log"
)

// DirMark は Opener.Args の中で、アプリのフォルダに置き換わる所。
const DirMark = "{dir}"

// Opener は、アプリごとの画面でフォルダを開くボタン1つ。GitHub はプログラムではないので、ここには入れない。
type Opener struct {
	ID      string `json:"id"`      // はじめからあるもの(OpenClaude など)か、足したプログラムの番号
	Name    string `json:"name"`    // ボタンの名前。はじめからあるものは空で、名前は画面が決める
	Program string `json:"program"` // 動かすプログラム。はじめからあるものは空
	Args    string `json:"args"`    // プログラムに渡す引数。DirMark はフォルダになる
}

// defaultOpeners は、はじめに並べるもの。
func defaultOpeners() []Opener {
	return []Opener{{ID: OpenClaude}, {ID: OpenCode}, {ID: OpenFolder}, {ID: OpenTerminal}}
}

func builtIn(id string) bool {
	return slices.ContainsFunc(defaultOpeners(), func(o Opener) bool { return o.ID == id })
}

// clean は o の前後の空白などを除く。使えないものならエラーを返す。
func (o Opener) clean() (Opener, error) {
	if builtIn(o.ID) {
		return Opener{ID: o.ID}, nil
	}
	o.Name, o.Args = strings.TrimSpace(o.Name), strings.TrimSpace(o.Args)
	o.Program = strings.Trim(strings.TrimSpace(o.Program), `"`) // エクスプローラーの「パスのコピー」は " で囲む
	switch {
	case o.Name == "":
		return o, errors.New(lang.T("ボタンの名前を入れてください", "Enter a name for the button"))
	case o.Program == "":
		return o, errors.New(lang.T("プログラムを選んでください", "Choose a program"))
	case strings.ContainsAny(o.Program, `/\`) && !filepath.IsAbs(o.Program):
		return o, fmt.Errorf(lang.T("プログラムは、C:\\ などから始まる場所か、名前だけで書いてください: %s", "Enter the full path to the program, or just its name: %s"), o.Program)
	case strings.Count(o.Args, `"`)%2 == 1:
		return o, errors.New(lang.T(`引数の " が閉じていません`, `A " in the arguments isn't closed`))
	}
	return o, nil
}

// cleanOpeners は同じものを除き、番号の無いものに番号を付ける。nil(決めていない)なら、はじめの並びにする。
// 使えないものは除いて、その理由を err で返す。
func cleanOpeners(os []Opener) (out []Opener, err error) {
	if os == nil {
		return defaultOpeners(), nil
	}
	used := map[string]bool{}
	for _, o := range os {
		used[o.ID] = true
	}
	out = []Opener{}
	seen := map[string]bool{"": true, OpenGitHub: true}
	for _, o := range os {
		o, e := o.clean()
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		if seen[o.ID] {
			if builtIn(o.ID) {
				continue
			}
			for n := 1; seen[o.ID] || used[o.ID]; n++ {
				o.ID = strconv.Itoa(n)
			}
		}
		seen[o.ID] = true
		out = append(out, o)
	}
	return out, err
}

// run は、足したプログラムのうち番号が id のもので dir を開く。無ければ ok は false。
func (a *App) run(id, dir string) (ok bool, err error) {
	for _, o := range a.Settings().Openers {
		if o.ID != id || o.Program == "" {
			continue
		}
		if a.opt.Run == nil {
			return true, errors.New(lang.T("ここではプログラムを動かせません", "Programs can't be run here"))
		}
		if err := a.opt.Run(o.Program, o.Args, dir); err != nil {
			log.Warn("プログラムで開けませんでした", "program", o.Program, "err", err)
			return true, err
		}
		return true, nil
	}
	return false, nil
}

// OpenerIcons は「開く」ボタンのアイコンを、Opener.ID ごとに画像のデータ URL で返す。取り出せないものは入れない。
func (a *App) OpenerIcons() map[string]string {
	out := map[string]string{}
	if a.opt.Icon == nil {
		return out
	}
	a.icon.Lock()
	defer a.icon.Unlock()
	for _, o := range a.Settings().Openers {
		key := o.ID
		if o.Program != "" {
			key = "program " + o.Program // 番号は、外したあとで別のプログラムに使うことがある
		}
		if x, ok := a.icons[key]; ok {
			out[o.ID] = x
			continue
		}
		b, err := a.opt.Icon(o.ID, o.Program)
		if err != nil || len(b) == 0 {
			log.Info("アイコンを取り出せません", "id", o.ID, "program", o.Program, "err", err)
			continue
		}
		out[o.ID] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		a.icons[key] = out[o.ID]
	}
	return out
}

// FillArgs は args の DirMark を dir にした、Windows のコマンドラインを返す。
// 空白や & のあるフォルダでも1つの引数になるように、" で囲んでいなければ囲む。
func FillArgs(args, dir string) string {
	// " の前の \ は、2つ書かないと " のほうを文字にしてしまう(D:\ など)
	closed := dir + dir[len(strings.TrimRight(dir, `\`)):]
	var b strings.Builder
	in := false // " の中にいる
	for {
		before, after, found := strings.Cut(args, DirMark)
		b.WriteString(before)
		if !found {
			return b.String()
		}
		in = in != (strings.Count(before, `"`)%2 == 1)
		switch {
		case !in:
			b.WriteString(`"` + closed + `"`)
		case strings.HasPrefix(after, `"`):
			b.WriteString(closed)
		default:
			b.WriteString(dir)
		}
		args = after
	}
}
