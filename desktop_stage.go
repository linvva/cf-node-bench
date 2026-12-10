package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	runengine "github.com/linvva/cf-node-bench/internal/run"
)

func (d *desktop) stageDialog(info *runengine.ResumeInfo, panel ui.Element) {
	selected := ui.NewSignal(max(0, slices.IndexFunc(info.Options, func(option runengine.ResumeOption) bool {
		return option.Available
	})))
	cancel := func() { d.stagePicker.Set(nil) }

	panel.Label("选择重测起点").Style(s.Width(690), s.MaxWidth(s.Percent(94)), s.Height(430),
		s.MaxHeight(s.Percent(92)), s.Padding(22, 24, 18), s.Gap(16), s.Radius(14),
		s.Background(surface)).Children(func() {
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text("选择重测起点").Style(pageTitle, s.FontSize(23))
			ui.Text("起点之前已完成的阶段会沿用上轮数据。").Style(quiet)
		})
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Gap(14)).Children(func() {
			ui.ScrollView().Style(s.Width(214), s.Shrink(0)).Children(func() {
				ui.RadioGroup(func() {
					for index, option := range info.Options {
						stageChoice(selected, index, option)
					}
				}).Label("重测阶段").Style(s.Width(s.Fill), s.Gap(6), s.Padding(3))
			})
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Background(canvas), s.Radius(10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(15)).Children(func() {
					ui.DynamicOn(selected.Get, func(index int) { stageDetails(info.Options[index]) })
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("返回").Style(button).OnClick(cancel)
			ui.Button(func() string {
				if info.Options[selected.Get()].Stage == runengine.StageRanking {
					return "重新排序"
				}
				return "开始重测"
			}).Style(mainButton).Disabled(func() bool {
				return d.busy.Get() || !info.Options[selected.Get()].Available
			}).OnClick(func() {
				option := info.Options[selected.Peek()]
				request := runengine.StartRequest{
					StartStage: option.Stage, BaseRunID: info.BaseRunID,
					AllowStaleCheckpoint: len(option.Warnings) > 0,
				}
				d.start(func() (string, error) { return d.app.StartRun(request) })
			})
		})
	})
}

func stageChoice(selected *ui.Signal[int], index int, option runengine.ResumeOption) {
	title := stageName(option.Stage)
	status := fmt.Sprintf("%d 条上轮记录", option.Input)
	if !option.Available {
		status = "暂不可用"
	}
	ui.RadioBase(selected, index).Label(title).Style(s.Direction(s.Horizontal), s.Align(s.Center),
		s.Width(s.Fill), s.MinHeight(54), s.Padding(8, 11), s.Gap(10), s.Radius(8),
		s.Background(surface), s.BorderWidth(1), s.BorderColor(line),
		s.Hover(s.Background(canvas)), s.Checked(s.Background(tint), s.BorderColor(accent))).
		Children(func() {
			ui.Box().Style(s.Width(14), s.Height(14), s.Shrink(0), s.Radius(7), s.BorderWidth(1),
				s.BorderColor(muted), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Show(func() bool { return selected.Get() == index }, func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(accent))
				})
			})
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Semibold), s.TextColor(ink)).AccessHidden(true)
				ui.Text(status).Style(quiet)
			})
		})
}

func stageDetails(option runengine.ResumeOption) {
	ui.Text(stageName(option.Stage)).Style(sectionTitle)
	ui.Text(stageReuse(option.Stage)).Style(s.FontSize(14), s.TextColor(ink))
	if option.Available && !option.MeasuredAt.IsZero() {
		ui.Text("上轮数据采集于 " + option.MeasuredAt.Local().Format("01-02 15:04")).Style(quiet)
	}
	if len(option.Warnings) > 0 || !option.Available {
		alertText := s.Hex("#654715")
		ui.Column().Style(s.Width(s.Fill), s.Padding(11), s.Gap(6),
			s.Background(s.Hex("#f9efdb")), s.Radius(8)).Children(func() {
			title := "开始前请核对"
			if !option.Available {
				title = "当前无法从此阶段重测"
			}
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(alertText))
			if len(option.Warnings) == 0 {
				ui.Text("这次保存的数据缺少该阶段所需的结果。").Style(quiet, s.TextColor(alertText))
			}
			for _, warning := range option.Warnings {
				ui.Text(warning).Style(quiet, s.TextColor(alertText), s.Width(s.Fill))
			}
		})
	}
}

func stageReuse(stage string) string {
	switch stage {
	case runengine.StageTCP:
		return "沿用已获取的候选节点，重新测连接、HTTPS 和带宽。"
	case runengine.StageQUIC:
		return "沿用已获取的候选节点，刷新域名解析，重新测 QUIC、HTTP/3 和带宽。"
	case runengine.StageHTTPS:
		return "沿用 TCP 连接结果，重新测 HTTPS 和带宽。"
	case runengine.StageHTTP3:
		return "沿用 QUIC 结果和域名解析，重新测 HTTP/3 和带宽。"
	case runengine.StageBandwidth:
		return "沿用连接和请求结果，重新测带宽并排序。"
	case runengine.StageRanking:
		return "使用已测得的延迟和带宽，按当前评分设置重新排序。"
	default:
		return "从此阶段重新开始测速。"
	}
}
