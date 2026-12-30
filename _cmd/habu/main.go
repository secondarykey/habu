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
	"net/url"
	"os"
	"strings"

	"github.com/secondarykey/habu/api"
	"github.com/secondarykey/habu/log"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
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

func main() { os.Exit(run()) }

func run() int {
	data := flag.String("data", "", "登録したもの(projects.json)と INBOX.md を置くフォルダ")
	flag.Parse()
	logs, logErr := startLog(*data)
	defer logs.Close()
	log.Notice("起動", "version", displayVersion(), "commit", buildCommit)

	terminalName, terminalIcon, openTerminal := terminal()
	paint := func() {} // ウィンドウの地の色を、今のテーマに合わせる
	var openDoc func(app, path string)
	var openNews func(app string)
	var openLog func(app, command string)
	svc, err := api.New(api.Options{
		Data:         *data,
		Version:      displayVersion(),
		Open:         openExternal,
		Terminal:     openTerminal,
		Run:          runProgram,
		Icon:         func(id, program string) ([]byte, error) { return openerIcon(id, program, terminalIcon) },
		TerminalName: terminalName,
		LogErr:       logErr,
		Language:     systemLanguage(),
		OnSettings:   func(api.Settings) { paint() },
		OpenDoc:      func(app, path string) { openDoc(app, path) },
		OpenNews:     func(app string) { openNews(app) },
		OpenLog:      func(app, command string) { openLog(app, command) },
	})
	if err != nil {
		log.Error("起動できません", "err", err)
		return 1
	}

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "Habu",
		Description: "手元のリポジトリを横断して見る",
		// 渡さないと、wails3 build の exe では Wails のログ(エラーも)が捨てられる
		Logger:   log.Logger(),
		Services: []application.Service{application.NewServiceWithOptions(svc, application.ServiceOptions{Route: api.ImageRoute})},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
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
	background := func() application.RGBA {
		theme := svc.Settings().Theme
		if theme == "dark" || theme == api.System && systemDark() {
			return application.NewRGB(27, 38, 54) // style.css の --bg と同じ
		}
		return application.NewRGB(246, 248, 251)
	}
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Habu " + displayVersion(),
		Width:            1360,
		Height:           900,
		MinWidth:         900,
		MinHeight:        560,
		Frameless:        true,
		BackgroundColour: background(), // 画面が出るまでと、大きさを変えているあいだに見える
		URL:              "/",
	})
	// 読むだけのウィンドウを残すと、もう一度起動しても元のウィンドウを出せないので、一緒に閉じる
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { app.Quit() })
	paint = func() {
		for _, w := range app.Window.GetAll() {
			w.SetBackgroundColour(background())
		}
		app.Event.Emit("settings") // 読むだけのウィンドウの色と言葉も変える(Reading.tsx)
	}
	// 読むだけのウィンドウを開く。何を出すかは values で決まる(main.tsx)
	read := func(title string, values url.Values) {
		q := values.Encode()
		if w, ok := app.Window.GetByName(q); ok {
			w.UnMinimise()
			w.Focus()
			app.Event.Emit("again", q) // 読み直す。中のリンクから別のものへ移っていたら、頼まれたものに戻す
			return
		}
		app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:             q,
			Title:            title, // 開いたら、Reading.tsx がプロジェクトの名前も付ける
			Width:            960,
			Height:           860,
			MinWidth:         480,
			MinHeight:        320,
			Frameless:        true,
			BackgroundColour: background(),
			URL:              "/?" + q,
		})
	}
	openDoc = func(name, path string) { read(path, url.Values{"app": {name}, "doc": {path}}) }
	openNews = func(name string) { read(name, url.Values{"app": {name}, "news": {"1"}}) }
	openLog = func(name, command string) { read(command, url.Values{"app": {name}, "log": {command}}) }
	app.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) { paint() })
	if err := app.Run(); err != nil {
		log.Error("異常終了", "err", err)
		return 1
	}
	return 0
}
