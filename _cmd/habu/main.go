// habu の画面。全アプリの「今どうなっているか」を横断して見る。
//
//	habu.exe                    登録したものなどは %APPDATA%\habu に置く
//	habu.exe -data D:\try       そのフォルダに置く(試すとき用)
//
// 状態を調べる・開くなどの処理は api と status パッケージにある。ここは Wails につなぐだけ。
package main

import (
	"embed"
	"flag"
	"log"
	"strings"

	"github.com/secondarykey/habu/api"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

// 版の正。書き換えは _cmd/build.go versionup / deploy で行う
//
//go:embed version
var version string

// _cmd/build.go ldflags が -ldflags -X で埋め込む。リリースのビルドでは buildVersion・buildLabel は空
var (
	buildVersion string // 次の版。空なら version の版
	buildLabel   string // 版の後ろに + で付ける印(DEV / Local)
	buildCommit  string // ビルドしたコミット。ログにだけ出す
)

// displayVersion は画面に出す版(0.2.2+DEV / 0.2.2+Local / 0.2.1)
func displayVersion() string {
	v := strings.TrimSpace(version)
	if buildVersion != "" {
		v = buildVersion
	}
	if buildLabel != "" {
		v += "+" + buildLabel
	}
	return v
}

func main() {
	data := flag.String("data", "", "登録したもの(projects.json)と INBOX.md を置くフォルダ")
	flag.Parse()
	log.Printf("habu %s %s", displayVersion(), buildCommit)

	terminalName, openTerminal := terminal()
	svc, err := api.New(api.Options{Data: *data, Version: displayVersion(), Open: openExternal, Terminal: openTerminal, TerminalName: terminalName})
	if err != nil {
		log.Fatal(err)
	}

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "habu",
		Description: "手元のリポジトリを横断して見る",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		// 枠の無いウィンドウの、大きさを変えられる端の幅。何も渡さないと 5px で、つかみにくい
		Flags: map[string]any{"system.resizeHandleWidth": 8, "system.resizeHandleHeight": 8},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.github.secondarykey.habu",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.UnMinimise()
					window.Focus()
				}
			},
		},
	})
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "habu " + displayVersion(),
		Width:            1360,
		Height:           900,
		MinWidth:         900,
		MinHeight:        560,
		Frameless:        true,
		BackgroundColour: application.NewRGB(27, 38, 54),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
