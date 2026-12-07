package main

import (
	_ "embed"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/iconpng"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

//go:embed assets/flowport.png
var iconPNG []byte

type settings struct{ Process, Proxy string }
type event struct {
	Kind, Message           string
	Active, Total, Up, Down int64
}
type panel struct {
	settings
	picker                      processPicker
	scanID                      uint64
	refresh                     app.Invalidator
	path, state, detail, result string
	stats                       event
	stop                        io.WriteCloser
	busy                        bool
}

func (p *panel) begin(action string) {
	exe, err := os.Executable()
	if err != nil {
		p.detail = err.Error()
		return
	}
	helper := "flowport-engine"
	engineDir := filepath.Join(filepath.Dir(exe), "engine")
	if runtime.GOOS == "windows" {
		helper += ".exe"
	} else if runtime.GOOS == "darwin" {
		engineDir = filepath.Join(filepath.Dir(exe), "..", "Resources", "engine")
	}
	cmd := exec.Command(filepath.Join(engineDir, helper), action, "--proxy", strings.TrimSpace(p.Proxy), "--process", strings.TrimSpace(p.Process))
	prepare(cmd)
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	output, err := cmd.StdoutPipe()
	if err != nil {
		p.detail = err.Error()
		return
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		p.detail = err.Error()
		return
	}
	if err = cmd.Start(); err != nil {
		input.Close()
		p.detail = "无法启动代理引擎 · " + err.Error()
		return
	}
	p.busy = true
	p.detail = ""
	p.stop = input
	if action == "run" {
		p.stats = event{}
		p.state = "正在启动"
		p.detail = "请留意系统授权提示。"
	} else {
		p.state = "正在测试"
		p.result = ""
	}
	if p.path != "" {
		data, _ := json.Marshal(p.settings)
		if err := os.WriteFile(p.path, data, 0600); err != nil {
			p.detail = "设置保存失败 · " + err.Error()
		}
	}
	go func() {
		scanner := bufio.NewScanner(output)
		reported := false
		for scanner.Scan() {
			var e event
			if json.Unmarshal(scanner.Bytes(), &e) != nil {
				continue
			}
			if e.Kind == "error" {
				reported = true
			}
			p.refresh.Post(func() {
				switch e.Kind {
				case "error":
					p.detail = e.Message
				case "check":
					p.result = e.Message
				case "ready":
					if p.state != "正在停止" {
						p.state = "代理已启动"
						p.detail = "规则已启用。暂停并继续下载以建立新连接。"
					}
				case "traffic":
					p.stats = e
				}
			})
		}
		err := cmd.Wait()
		input.Close()
		p.refresh.Post(func() {
			if err != nil && !reported && p.state != "正在停止" {
				p.detail = strings.TrimSpace(diagnostic.String())
				if p.detail == "" {
					p.detail = err.Error()
				}
			} else if err == nil && action == "run" {
				p.detail = "进程规则已停止。"
			}
			p.state = "已停止"
			p.busy = false
			p.stop = nil
			p.stats.Active = 0
		})
	}()
}

func amount(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	value := float64(n)
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

func metric(c ui.C, label, value string) {
	ui.Column(c).Grow(1).Pad(14).Gap(6).Radius(9).Background(c.Theme().Card).Children(func() {
		ui.Text(c, label).FontSize(12).Muted()
		ui.Text(c, value).FontSize(19).Bold()
	})
}

func (p *panel) view(c ui.C) {
	if p.picker.open {
		p.showPicker(c)
		return
	}
	ui.Column(c).Fill().Pad(24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "FlowPort").Bold().FontSize(28)
			ui.Spacer(c)
			state := ui.Text(c, p.state).FontSize(14).Bold()
			if p.state == "代理已启动" {
				state.Color(c.Theme().Success)
			}
		})
		ui.Scroll(c).Grow(1).Gap(14).Children(func() {
			ui.Column(c).FillWidth().Pad(16).Gap(10).Radius(10).Background(c.Theme().Card).Children(func() {
				ui.Text(c, "应用代理规则").Bold().FontSize(17)
				if p.busy {
					ui.Text(c, "目标进程    "+p.Process)
					ui.Text(c, "上游代理    "+p.Proxy)
				} else {
					if ui.Button(c, "选择运行中的进程").Clicked() {
						p.picker = processPicker{open: true, mode: "按名称"}
						p.reloadProcesses()
					}
					ui.TextField(c, &p.Process, "进程名称片段或 PID", "LM Studio").FillWidth()
					ui.TextField(c, &p.Proxy, "本地代理地址", "http://127.0.0.1:7890").FillWidth()
					ui.Text(c, "HTTP 填 http://地址:端口，SOCKS5 可直接填地址:端口").FontSize(12).Muted()
				}
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					if !p.busy {
						if ui.Button(c, "启动代理").Clicked() {
							p.begin("run")
						}
						if !p.busy && ui.Button(c, "测试上游").Clicked() {
							p.begin("check")
						}
					} else if p.state != "正在测试" && p.state != "正在停止" {
						if ui.Button(c, "停止代理").Clicked() {
							p.state = "正在停止"
							p.stop.Close()
						}
					}
				})
				if p.result != "" {
					ui.Text(c, p.result).Muted().FontSize(13)
				}
			})
			ui.Text(c, "本次连接").FontSize(17).Bold()
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				metric(c, "活跃 / 累计", fmt.Sprintf("%d / %d", p.stats.Active, p.stats.Total))
				metric(c, "接收", amount(p.stats.Down))
				metric(c, "发送", amount(p.stats.Up))
			})
			if p.stats.Message != "" {
				ui.Text(c, p.stats.Message).FontSize(13)
			}
			if p.detail != "" {
				ui.Text(c, p.detail).FontSize(13).Muted()
			}
		})
	})
}

func main() {
	p := &panel{settings: settings{"LM Studio", "127.0.0.1:7890"}, state: "已停止"}
	if dir, err := os.UserConfigDir(); err == nil {
		dir = filepath.Join(dir, "FlowPort")
		if os.MkdirAll(dir, 0700) == nil {
			p.path = filepath.Join(dir, "settings.json")
			if data, err := os.ReadFile(p.path); err == nil {
				var saved settings
				if json.Unmarshal(data, &saved) == nil && saved.Proxy != "" && saved.Process != "" {
					p.settings = saved
				}
			}
		}
	}
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: p.view, Theme: &theme})
	icon, err := iconpng.Decode(iconPNG)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	config := ui.Configure(page, app.Config{Title: "FlowPort · 应用代理", Icon: icon, Width: 610, Height: 550, Invalidator: &p.refresh})
	var canvas gfx.Canvas
	if err := app.RunCanvas(config, &canvas); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if p.stop != nil {
		p.stop.Close()
	}
}
