package main

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/source"
)

func (d *desktop) sourcesView() {
	heading("在线数据源", "在线测速会读取所有启用的节点列表。")
	selected := ui.NewSignal("")
	items := func() []source.HTTPSource { return d.data.Get().Sources }
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Button("添加数据源").Style(mainButton).Disabled(d.busy).OnClick(func() { selected.Set("+") })
		ui.Text(func() string {
			count := 0
			list := items()
			for _, item := range list {
				if item.Enabled {
					count++
				}
			}
			return fmt.Sprintf("已启用 %d / %d", count, len(list))
		}).Style(quiet)
	})
	columns := []ui.TableColumn{
		{Title: "数据源", Width: 166}, {Title: "URL", MinWidth: 220}, {Title: "最近读取", Width: 134},
	}
	table := ui.Table(items, func(item source.HTTPSource) string { return item.ID }, columns, func(item source.HTTPSource, col int) {
		status := "尚未读取"
		switch {
		case !item.Enabled:
			status = "已停用"
		case item.LastStatus == "可用":
			status = fmt.Sprintf("%d 个节点", item.NodeCount)
		case item.LastStatus != "":
			status = "读取失败"
		}
		ui.Text([]string{item.Name, item.URL, status}[col]).Style(s.SingleLine(true))
	}).Select(selected)
	styleTable(table, len(columns)-1).Style(panel, s.Grow(1), s.MinHeight(90), s.Padding(6))
	ui.DynamicOn(selected.Get, func(id string) {
		if id == "" {
			return
		}
		var item source.HTTPSource
		for _, saved := range d.data.Peek().Sources {
			if saved.ID == id {
				item = saved
				break
			}
		}
		title := "编辑数据源"
		if id == "+" {
			title = "添加数据源"
			item.Enabled = true
		}
		enabled := ui.NewSignal(item.Enabled)
		fields := []formField{textField("名称", &item.Name), textField("节点列表 URL", &item.URL)}
		if item.LastStatus != "" && item.LastStatus != "可用" {
			ui.Text("最近错误：" + item.LastStatus).Style(quiet)
		}
		formSection(title, "", func() {
			formGrid(2, fields...)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Checkbox(enabled, "用于在线测速")
				ui.Spacer()
				if id != "+" {
					ui.Button("删除…").Style(button).Disabled(d.busy).OnClick(func() {
						d.confirm("删除这个数据源？", item.Name, "删除", func() {
							if d.saveSource(id, nil) {
								selected.Set("")
							}
						})
					})
				}
				ui.Button("保存数据源").Style(mainButton).Disabled(d.busy).OnClick(func() {
					_ = readFields(fields)
					item.Enabled = enabled.Peek()
					if d.saveSource(id, &item) && id == "+" {
						selected.Set("")
					}
				})
			})
		})
	})
}

func (d *desktop) saveSource(id string, item *source.HTTPSource) bool {
	list := d.app.store.Sources()
	if id == "+" && item != nil {
		list = append(list, *item)
	} else {
		for i, old := range list {
			if old.ID != id {
				continue
			}
			if item == nil {
				list = append(list[:i], list[i+1:]...)
			} else {
				updated := source.HTTPSource{ID: old.ID, Name: item.Name, URL: item.URL, Enabled: item.Enabled}
				if old.URL == updated.URL {
					updated.LastFetched, updated.LastStatus, updated.NodeCount = old.LastFetched, old.LastStatus, old.NodeCount
				}
				list[i] = updated
			}
			break
		}
	}
	if err := d.app.SaveSources(list); err != nil {
		d.report("保存数据源失败", err)
		return false
	}
	d.refresh()
	d.notice.Set("已保存数据源。")
	return true
}

//go:embed LICENSE
var applicationLicense string

//go:embed internal/region/Unicode-3.0.txt
var unicodeLicense string

func (d *desktop) updateView() {
	heading("应用与更新", "CF Node Bench · "+d.data.Peek().Version)
	formSection("软件更新", "", func() {
		ui.Text(func() string {
			state := d.update.Get()
			switch state.Status {
			case "checking":
				return "正在检查更新…"
			case "available":
				return "发现新版本 " + state.Version
			case "downloading":
				if state.Size > 0 {
					return fmt.Sprintf("正在下载 %d%%", min(100, state.Downloaded*100/state.Size))
				}
				return "正在下载并验证…"
			case "ready":
				return "已下载并验证 " + state.Version
			case "idle":
				return "当前已是最新版本。"
			default:
				return state.Error
			}
		}).Style(quiet)
		ui.Show(func() bool { return strings.TrimSpace(d.update.Get().Notes) != "" }, func() {
			ui.Text(func() string { return strings.TrimSpace(d.update.Get().Notes) }).Style(quiet, s.Width(s.Fill))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.DynamicOn(func() string { return d.update.Get().Status }, func(state string) {
				action := func(fn func() (UpdateState, error)) func() {
					return func() { go func() { _, _ = fn() }() }
				}
				switch state {
				case "available":
					ui.Button("下载更新").Style(mainButton).OnClick(action(d.app.DownloadUpdate))
				case "ready":
					ui.Button("重启并更新").Style(mainButton).Disabled(d.busy).OnClick(func() {
						go func() {
							if err := d.app.RestartForUpdate(); err != nil {
								d.post(func() { d.report("重启更新失败", err) })
							}
						}()
					})
				case "unavailable":
				default:
					ui.Button("检查更新").Style(button).Disabled(state == "checking" || state == "downloading").OnClick(action(d.app.CheckForUpdate))
				}
			})
			ui.Button("打开 GitHub Releases ↗").Style(button).OnClick(d.openReleases)
			ui.Button("许可证…").Style(button).OnClick(d.showLicenses)
		})
	})
}

func (d *desktop) showLicenses() {
	mygo.NewWindow(mygo.WindowOptions{
		Title: "许可证", Width: 750, Height: 580, Parent: d.window,
		Content: ui.View(func() {
			ui.Current().SetTheme(ui.LightTheme().WithAccent(accent))
			tab := ui.NewSignal(0)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
				ui.Tabs(tab, "GNU GPL", "Unicode CLDR")
				ui.DynamicOn(tab.Get, func(index int) {
					document := applicationLicense
					if index == 1 {
						document = unicodeLicense
					}
					ui.TextArea(ui.NewSignal(document)).ReadOnly(true).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
				})
			})
		}),
	})
}
