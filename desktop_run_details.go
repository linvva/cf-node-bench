package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
)

const (
	dashboardNodes = iota
	dashboardStages
	dashboardResults
)

type runDashboardTarget struct {
	id   string
	live bool
}

func (d *desktop) runDetails() {
	run := ui.Untrack(d.history)
	if run.RunID != "" {
		d.runInspector.Set(&runDashboardTarget{id: run.RunID})
	}
}

func (d *desktop) openLiveDashboard() {
	if progress := d.progress.Peek(); progress != nil {
		d.runInspector.Set(&runDashboardTarget{id: progress.RunID, live: true})
	}
}

func (d *desktop) runDetailsDialog(target *runDashboardTarget, dialog ui.Element) {
	tab := ui.NewSignal(dashboardStages)
	if target.live {
		tab.Set(dashboardNodes)
	}
	filter := ui.NewSignal(dashboardFilter{})
	live := func() *model.RunProgress {
		if progress := d.progress.Get(); progress != nil && progress.RunID == target.id {
			return progress
		}
		return nil
	}
	run := func() model.RunSummary {
		for _, summary := range d.data.Get().History {
			if summary.RunID == target.id {
				return summary
			}
		}
		if progress := live(); progress != nil {
			return model.RunSummary{
				State: progress.State, RunID: progress.RunID, StartedAt: progress.StartedAt, Mode: progress.Mode,
				LocalFiles: progress.LocalFiles, Stages: progress.Stages, Failures: progress.Failures,
				LogicalCandidates: progress.LogicalCandidates, DownloadCheck: progress.DownloadCheck,
				WorkerHost: progress.WorkerHost, CheckpointWarning: progress.CheckpointWarning, NodeTests: progress.NodeTests,
			}
		}
		return model.RunSummary{}
	}
	drillDown := func(next dashboardFilter) {
		filter.Set(next)
		tab.Set(dashboardNodes)
	}
	dialog.Label("测速看板").Style(inspectionDialog).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text("测速看板").Style(pageTitle, s.FontSize(25))
				ui.Text(func() string { return runDetailContext(run()) }).Style(quiet)
			})
			ui.Show(func() bool { return activeStage(live()).Name == "bandwidth" && d.busy.Get() }, func() {
				ui.Button("暂停").Style(button).Disabled(func() bool { return d.stopping.Get() != "" }).OnClick(d.pause)
			})
			ui.Show(func() bool { return live() != nil && d.busy.Get() }, func() {
				ui.Button("取消测速…").Style(plainButton).Disabled(func() bool { return d.stopping.Get() != "" }).OnClick(d.cancel)
			})
			ui.Button("关闭").Style(button).OnClick(func() { d.runInspector.Set(nil) })
		})
		ui.Show(func() bool { return live() != nil }, func() {
			d.dashboardLiveHeader(live)
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				detailMetric("本轮总耗时", func() string { return runWallTime(run()) }, tint)
				detailMetric("候选节点", func() string { return runCandidateCount(run()) }, canvas)
				detailMetric("保留节点", func() string { return strconv.Itoa(len(run().Results)) }, canvas)
			})
		})
		ui.Tabs(tab, "节点明细", "阶段与诊断", "入选节点").Label("看板内容").Style(s.Width(s.Fill))
		ui.TabPanels(tab, func() { dashboardNodeTable(run, filter) }, func() {
			ui.ScrollView().KeepScrollbars(true).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Dynamic(func() {
					summary := run()
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start), s.PaddingRight(9)).Children(func() {
						runStageBreakdown(summary.Stages, func(stage string) { drillDown(dashboardFilter{stage: stage}) })
						runDiagnostics(summary, func(reason model.FailureReason) {
							drillDown(dashboardFilter{reason: reason})
						})
					})
				})
			})
		}, func() { d.dashboardResultsTable(run) }).Style(s.Width(s.Fill))
	})
}

func (d *desktop) dashboardLiveHeader(live func() *model.RunProgress) {
	stage := func() model.StageProgress { return activeStage(live()) }
	ui.Row().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		detailMetric("当前阶段", func() string {
			if message := d.stopping.Get(); message != "" {
				return message
			}
			return stageName(stage().Name)
		}, tint)
		detailMetric("本轮用时", func() string {
			if progress := live(); progress != nil {
				return formatDetailDuration(time.Since(progress.StartedAt))
			}
			return "—"
		}, canvas)
		detailMetric("阶段用时", func() string {
			return formatDetailDuration(time.Duration(stage().DurationMS) * time.Millisecond)
		}, canvas)
		ui.Show(func() bool { return stage().Queue != nil }, func() {
			detailMetric("新节点通过", func() string {
				if queue := stage().Queue; queue != nil {
					return fmt.Sprintf("%d / %d", queue.Passed, queue.Target)
				}
				return "—"
			}, canvas)
		})
	})
	ui.Text(func() string {
		if progress := live(); progress != nil {
			return dashboardLiveCounts(*progress)
		}
		return ""
	}).Style(quiet)
	ui.Show(func() bool { return stageFraction(stage()) >= 0 }, func() {
		ui.ProgressBar(func() float64 { return max(0, stageFraction(stage())) }).
			Label("当前阶段进度").Style(s.Width(s.Fill), s.Height(4), s.Background(tint), s.TextColor(accent))
	})
}

func dashboardLiveCounts(progress model.RunProgress) string {
	active := 0
	for _, test := range progress.NodeTests {
		if test.State == model.NodeTestRunning {
			active++
		}
	}
	stage := activeStage(&progress)
	label := "正在测"
	if progress.Mode == model.ModeH3 && stage.Name != "dns" {
		label = "在测端点"
	}
	if queue := stage.Queue; queue != nil {
		return fmt.Sprintf("%s %d · 本批待测新节点 %d · 可用结果 %d", label, active, queue.Pending, progress.AvailableResults)
	}
	if stage.Input > 0 {
		return fmt.Sprintf("%s %d · 候选 %d · 通过 %d · 未通过 %d", label, active, stage.Input, stage.Passed, stage.Failed)
	}
	return fmt.Sprintf("%s %d", label, active)
}

func runDetailContext(run model.RunSummary) string {
	source := "在线数据源"
	if run.LocalFiles {
		source = "本地文件"
	}
	context := runStatus(run) + " · " + modeName(run.Mode == model.ModeH3) + " · " + source
	if !run.StartedAt.IsZero() {
		context += " · " + run.StartedAt.Local().Format("2006-01-02 15:04")
	}
	return context
}

func detailMetric(label string, value func() string, background s.Color) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(4), s.Padding(11, 14),
		s.Background(background), s.Radius(8)).Children(func() {
		ui.Text(label).Style(quiet)
		ui.Text(value).Style(s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(ink), s.FontFeatures("tnum"), s.SingleLine(true))
	})
}

func runWallTime(run model.RunSummary) string {
	if run.StartedAt.IsZero() || run.FinishedAt.IsZero() || run.FinishedAt.Before(run.StartedAt) {
		return "—"
	}
	return formatDetailDuration(run.FinishedAt.Sub(run.StartedAt))
}

func runCandidateCount(run model.RunSummary) string {
	if run.LogicalCandidates > 0 {
		return strconv.Itoa(run.LogicalCandidates)
	}
	for _, stage := range run.Stages {
		if stage.Name != "filter" {
			continue
		}
		if stage.State == "completed" || stage.State == "reused" && stage.Passed+stage.Failed > 0 {
			return strconv.Itoa(stage.Passed)
		}
	}
	return "—"
}

func formatDetailDuration(duration time.Duration) string {
	if duration < time.Second {
		return fmt.Sprintf("%d ms", duration.Milliseconds())
	}
	if duration < time.Minute {
		return fmt.Sprintf("%.1f 秒", duration.Seconds())
	}
	seconds := int64(duration.Round(time.Second) / time.Second)
	if seconds >= 3600 {
		return fmt.Sprintf("%d 小时 %d 分", seconds/3600, seconds/60%60)
	}
	return fmt.Sprintf("%d 分 %d 秒", seconds/60, seconds%60)
}

func runStageBreakdown(stages []model.StageProgress, selectStage func(string)) {
	var maxStageMS int64
	for _, stage := range stages {
		if stageHasTiming(stage) {
			maxStageMS = max(maxStageMS, stage.DurationMS)
		}
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(line), s.Radius(10)).Children(func() {
		ui.Text("阶段明细").Style(sectionTitle, s.FontSize(16), s.Padding(12, 12, 8))
		if len(stages) == 0 {
			ui.Text("此记录没有分阶段统计。").Style(quiet, s.Padding(0, 12, 12))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Background(canvas), s.Padding(7, 12), s.Gap(8)).Children(func() {
			ui.Text("阶段").Style(quiet, s.Grow(1))
			ui.Text("通过").Style(quiet, s.Width(38), s.TextAlign(s.End))
			ui.Text("未通过").Style(quiet, s.Width(49), s.TextAlign(s.End))
			ui.Text("记录耗时").Style(quiet, s.Width(90), s.TextAlign(s.End))
		})
		for _, stage := range stages {
			runStageRow(stage, maxStageMS, selectStage)
		}
	})
}

func runStageRow(stage model.StageProgress, maxStageMS int64, selectStage func(string)) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(41), s.Padding(7, 12), s.Gap(8),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(canvas)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			switch stage.Name {
			case "dns", "tcp", "https", "quic", "http3", "retained", "bandwidth":
				ui.Button(stageName(stage.Name)).Style(plainButton, s.Height(24), s.PaddingX(4), s.TextColor(accent)).
					OnClick(func() { selectStage(stage.Name) })
			default:
				ui.Text(stageName(stage.Name)).Style(s.TextColor(ink), s.FontWeight(s.Medium))
			}
			switch stage.State {
			case "reused":
				ui.Text("沿用上轮").Style(quiet, s.FontSize(11))
			case "skipped":
				ui.Text("已跳过").Style(quiet, s.FontSize(11))
			case "cancelled":
				ui.Text("已中止").Style(quiet, s.FontSize(11))
			}
		})
		passed, failed := "—", "—"
		if stage.State != "skipped" && (stage.State != "reused" || stage.Passed+stage.Failed > 0) {
			passed, failed = strconv.Itoa(stage.Passed), strconv.Itoa(stage.Failed)
		}
		ui.Text(passed).Style(s.Width(38), s.TextAlign(s.End), s.TextColor(ink), s.FontFeatures("tnum"))
		ui.Text(failed).Style(s.Width(49), s.TextAlign(s.End), s.TextColor(muted), s.FontFeatures("tnum"))
		ui.Column().Style(s.Width(90), s.Gap(3), s.Align(s.End)).Children(func() {
			if !stageHasTiming(stage) {
				ui.Text("—").Style(quiet)
				return
			}
			ui.Text(formatDetailDuration(time.Duration(stage.DurationMS)*time.Millisecond)).
				Style(quiet, s.TextColor(ink), s.FontFeatures("tnum"))
			if maxStageMS > 0 && stage.DurationMS > 0 {
				share := 100 * float32(stage.DurationMS) / float32(maxStageMS)
				ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(tint), s.Radius(2)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(share)), s.Height(s.Fill), s.Background(accent), s.Radius(2))
				})
			}
		})
	})
}

func stageHasTiming(stage model.StageProgress) bool {
	return stage.State != "reused" && stage.State != "skipped" && stage.DurationMS >= 0
}

func runDiagnostics(run model.RunSummary, selectFailure func(model.FailureReason)) {
	ui.Column().Style(s.Width(s.Percent(30)), s.MinWidth(256), s.MaxWidth(560), s.Shrink(0), s.Gap(10)).Children(func() {
		if run.WorkerHost != "" {
			ui.Column().Style(panel, s.Gap(6), s.Padding(12)).Children(func() {
				ui.Text("HTTP/3 验证域名").Style(sectionTitle, s.FontSize(16))
				ui.Text(run.WorkerHost).Style(quiet, s.SingleLine(true)).TooltipTruncated()
			})
		}
		if check := run.DownloadCheck; check != nil {
			ui.Column().Style(panel, s.Gap(7), s.Padding(12)).Children(func() {
				ui.Text("下载地址预检").Style(sectionTitle, s.FontSize(16))
				if check.Host != "" {
					ui.Text(check.Host).Style(quiet, s.SingleLine(true)).TooltipTruncated()
				}
				ui.Text(fmt.Sprintf("%d / %d 通过", check.Passed, check.Sampled)).
					Style(s.FontWeight(s.Semibold), s.TextColor(ink))
				runFailureRows(check.Failures, nil)
			})
		}
		ui.Column().Style(panel, s.Gap(8), s.Padding(12)).Children(func() {
			ui.Text("失败与筛除").Style(sectionTitle, s.FontSize(16))
			if !runFailureRows(run.Failures, selectFailure) {
				ui.Text("无失败或筛除记录。").Style(quiet)
			}
		})
		if run.CheckpointWarning != "" {
			ui.Column().Style(s.Width(s.Fill), s.Background(s.Hex("#f9efdb")), s.Radius(8),
				s.Padding(12), s.Gap(6)).Children(func() {
				ui.Text("进度保存提示").Style(s.FontWeight(s.Semibold), s.TextColor(s.Hex("#654715")))
				ui.Text(run.CheckpointWarning).Style(quiet, s.TextColor(s.Hex("#654715")))
			})
		}
	})
}

func runFailureRows(failures map[model.FailureReason]int, selectFailure func(model.FailureReason)) bool {
	reasons := make([]model.FailureReason, 0, len(failures))
	for reason, count := range failures {
		if count > 0 {
			reasons = append(reasons, reason)
		}
	}
	slices.SortFunc(reasons, func(a, b model.FailureReason) int {
		if order := cmp.Compare(failures[b], failures[a]); order != 0 {
			return order
		}
		return cmp.Compare(a, b)
	})
	for _, reason := range reasons {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			if selectFailure == nil {
				ui.Text(failureDescription(reason)).Style(quiet, s.Grow(1), s.MinWidth(0))
			} else {
				ui.Button(failureDescription(reason)).Style(plainButton, s.Height(25), s.PaddingX(4), s.TextColor(accent)).
					OnClick(func() { selectFailure(reason) })
				ui.Spacer()
			}
			ui.Text(strconv.Itoa(failures[reason])).Style(s.FontWeight(s.Medium), s.TextColor(ink), s.FontFeatures("tnum"))
		})
	}
	return len(reasons) > 0
}
