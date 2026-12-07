package main

import (
	"fmt"
	"github.com/vivaui/viva/ui"
	"sort"
	"strconv"
	"strings"
)

type processEntry struct {
	Name string
	PID  int
}
type processPicker struct {
	open, loading                  bool
	mode, query, previous, problem string
	entries                        []processEntry
	page                           int
}

func (p *panel) reloadProcesses() {
	p.picker.loading = true
	p.picker.problem = ""
	p.scanID++
	id := p.scanID
	go func() {
		entries, err := runningProcesses()
		sort.Slice(entries, func(i, j int) bool {
			a, b := entries[i], entries[j]
			if a.Name == b.Name {
				return a.PID < b.PID
			}
			x, y := strings.ToLower(a.Name), strings.ToLower(b.Name)
			if x == y {
				return a.Name < b.Name
			}
			return x < y
		})
		p.refresh.Post(func() {
			if !p.picker.open || p.scanID != id {
				return
			}
			p.picker.loading = false
			if err != nil {
				p.picker.problem = "读取进程失败 · " + err.Error()
				return
			}
			p.picker.entries = entries
		})
	}()
}

type processRow struct{ label, rule string }

func (s *processPicker) matches(current string) []processRow {
	query := strings.ToLower(strings.TrimSpace(s.query))
	rows := make([]processRow, 0, len(s.entries))
	for i := 0; i < len(s.entries); {
		e := s.entries[i]
		pid := strconv.Itoa(e.PID)
		if s.mode == "按 PID" {
			i++
			if strings.Contains(strings.ToLower(e.Name), query) || strings.Contains(pid, query) {
				rows = append(rows, processRow{e.Name + "   ·   PID " + pid, pid})
			}
			continue
		}
		end := i + 1
		for end < len(s.entries) && s.entries[end].Name == e.Name {
			end++
		}
		if strings.Contains(strings.ToLower(e.Name), query) {
			rows = append(rows, processRow{fmt.Sprintf("%s   ·   %d 个进程", e.Name, end-i), e.Name})
		}
		i = end
	}
	for i, row := range rows {
		if strings.EqualFold(row.rule, current) || strings.EqualFold(strings.TrimSuffix(row.rule, ".exe"), current) {
			copy(rows[1:i+1], rows[:i])
			rows[0] = row
			break
		}
	}
	return rows
}

func (p *panel) showPicker(c ui.C) {
	s := &p.picker
	ui.Column(c).Fill().Pad(20).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "选择运行中的进程").FontSize(21).Bold()
			ui.Spacer(c)
			if !s.loading && ui.Button(c, "刷新").Clicked() {
				p.reloadProcesses()
			}
			if ui.Button(c, "返回").Clicked() {
				s.open = false
			}
		})
		ui.Choice(c, &s.mode, []string{"按名称", "按 PID"}, nil)
		ui.TextField(c, &s.query, "搜索进程", "输入名称筛选，按 PID 时也可以输入编号").FillWidth()
		key := s.mode + "\n" + s.query
		if key != s.previous {
			s.page = 0
			s.previous = key
		}
		rows := s.matches(p.Process)
		const perPage = 8
		pages := max(1, (len(rows)+perPage-1)/perPage)
		s.page = min(s.page, pages-1)
		ui.Scroll(c).Grow(1).Gap(5).Children(func() {
			switch {
			case s.problem != "":
				ui.Text(c, s.problem)
			case s.loading && len(s.entries) == 0:
				ui.Text(c, "正在读取进程…").Muted()
			case len(rows) == 0:
				ui.Text(c, "没有匹配的进程").Muted()
			default:
				start := s.page * perPage
				for _, row := range rows[start:min(start+perPage, len(rows))] {
					if ui.Button(c, row.label).FillWidth().Clicked() {
						p.Process = row.rule
						s.open = false
					}
				}
			}
		})
		ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Textf(c, "%d 项 · 第 %d / %d 页", len(rows), s.page+1, pages).Muted()
			ui.Spacer(c)
			if s.page > 0 && ui.Button(c, "上一页").Clicked() {
				s.page--
			}
			if s.page+1 < pages && ui.Button(c, "下一页").Clicked() {
				s.page++
			}
		})
	})
}
