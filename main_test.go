package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPickRunningProcess(t *testing.T) {
	p := &panel{settings: settings{"LM Studio", "127.0.0.1:7890"}, state: "已停止"}
	page := ui.NewPage(ui.PageConfig{View: p.view})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 610, Height: 550, Invalidator: &p.refresh}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	click := func(label string) {
		t.Helper()
		for _, h := range d.Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				if err := d.Click(h.Bounds.X+h.Bounds.Width/2, h.Bounds.Y+h.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("missing control %q", label)
	}
	click("选择运行中的进程")
	for deadline := time.Now().Add(5 * time.Second); p.picker.loading && time.Now().Before(deadline); {
		if err := d.Pump(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond * 10)
	}
	if len(p.picker.entries) == 0 {
		t.Fatalf("no running processes: %s", p.picker.problem)
	}
	for _, row := range p.picker.matches(p.Process) {
		if strings.Contains(row.label, "LM Studio") {
			t.Log(row.label)
		}
	}
	click("按 PID")
	click("搜索进程")
	pid := strconv.Itoa(os.Getpid())
	if err := d.Type(pid); err != nil {
		t.Fatal(err)
	}
	for _, row := range p.picker.matches(p.Process) {
		if row.rule == pid {
			click(row.label)
			break
		}
	}
	if p.Process != pid || p.picker.open {
		t.Fatalf("selected %q, query %q", p.Process, p.picker.query)
	}
}

func TestControlsFollowSessionState(t *testing.T) {
	p := &panel{settings: settings{"LM Studio", "127.0.0.1:7890"}, state: "已停止"}
	page := ui.NewPage(ui.PageConfig{View: p.view})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 610, Height: 550, Invalidator: &p.refresh}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	check := func(wantStart, wantStop bool) {
		t.Helper()
		labels := map[string]bool{}
		for _, hit := range d.Snapshot().Hits {
			if !hit.IsLabel && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				labels[hit.Label] = true
			}
		}
		if labels["启动代理"] != wantStart || labels["停止代理"] != wantStop || labels["测试上游"] != wantStart {
			t.Fatalf("unexpected controls: %v", labels)
		}
	}
	check(true, false)
	p.busy, p.state = true, "代理已启动"
	p.refresh.Invalidate()
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
	check(false, true)
}
