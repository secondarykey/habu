package api

import (
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/secondarykey/habu/runs"
	"github.com/secondarykey/habu/status"
)

// 登録してあるコマンドだけを動かし、出力を読めること。調べ直さなくても、登録したらすぐ動かせること
func TestRunCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows のほかでは、まだ動かせない")
	}
	a := newApp(t, t.TempDir(), newData(t), nil)
	r, err := a.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	c := status.Command{Name: "greet", Line: "echo hello& exit 2"}
	if err := a.RunCommand("Tools/foo", c); err == nil {
		t.Error("登録していないのに動かせた")
	}
	e, err := a.EditProject("Tools/foo", status.Project{Cat: "Tools", Name: "foo", Dir: r.Apps[0].Dir, Commands: []status.Command{c}})
	if err != nil || !slices.Equal(e.Report.Apps[0].Commands, []status.Command{c}) || r.Apps[0].Commands != nil {
		t.Fatalf("%+v, %v", e, err)
	}
	if err := a.RunCommand("Tools/foo", status.Command{Name: c.Name, Line: c.Line + " x"}); err == nil {
		t.Error("登録と違うものを動かした")
	}
	if _, err := a.CommandLog("Tools/foo", c.Name, "", ""); err == nil {
		t.Error("動かしていないのに出力がある")
	}
	if err := a.RunCommand("Tools/foo", c); err != nil {
		t.Fatal(err)
	}
	var now CommandRuns
	for range 100 {
		if now = a.CommandRuns(); now.Latest[0].State != runs.Running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	x := now.Latest[0]
	if len(now.Latest) != 1 || !x.Unseen || x.State != runs.Failed || x.Code != 2 || x.Dir != r.Apps[0].Dir {
		t.Fatalf("%+v", now)
	}
	if err := a.SeenCommand(x.Dir, x.ID); err != nil || a.CommandRuns().Latest[0].Unseen {
		t.Errorf("気づいたのに残っている: %v", err)
	}
	l, err := a.CommandLog("Tools/foo", c.Name, "", "")
	if err != nil || l.Text != "hello\n" || l.Same || len(l.History) != 1 {
		t.Fatalf("%+v, %v", l, err)
	}
	if l, err := a.CommandLog("Tools/foo", c.Name, l.Run.ID, l.Mark); err != nil || !l.Same || l.Text != "" {
		t.Errorf("%+v, %v", l, err)
	}
	if err := a.StopCommand("Tools/foo", l.Run.ID); err != nil {
		t.Errorf("終わったものを止めたらエラー: %v", err)
	}
	if d, err := a.Detail("Tools/foo"); err != nil || len(d.App.Commands) != 1 {
		t.Errorf("調べ直したら消えた: %+v, %v", d, err)
	}
}
