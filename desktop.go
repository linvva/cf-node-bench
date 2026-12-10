package main

import (
	_ "embed"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
	runengine "github.com/linvva/cf-node-bench/internal/run"
)

//go:embed build/appicon.png
var appIcon []byte

var (
	canvas    = s.Hex("#f6f7f4")
	surface   = s.Hex("#ffffff")
	ink       = s.Hex("#17241e")
	muted     = s.Hex("#54635a")
	accent    = s.Hex("#226348")
	line      = s.Hex("#dce4dd")
	tint      = s.Hex("#eaf1eb")
	hero      = s.Hex("#14382b")
	heroPanel = s.Hex("#214a3b")
	heroText  = s.Hex("#f4fbf5")
	heroMuted = s.Hex("#bad5c4")

	pageTitle    = s.Of(s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(ink))
	sectionTitle = s.Of(s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(ink))
	quiet        = s.Of(s.FontSize(13), s.TextColor(muted))
	panel        = s.Of(s.Width(s.Fill), s.Gap(14), s.Padding(20), s.Background(surface),
		s.BorderWidth(1), s.BorderColor(line), s.Radius(12))
	inspectionDialog = s.Of(s.Width(s.Percent(100)), s.Height(s.Percent(100)), s.MaxWidth(s.Fill),
		s.Padding(20), s.Gap(12), s.Radius(14), s.Background(surface))
	button = s.Of(s.Height(34), s.PaddingX(12), s.Radius(7), s.TextColor(ink), s.BorderColor(line),
		s.Background(surface), s.Hover(s.Background(tint)), s.Pressed(s.Background(line)))
	plainButton = s.Of(button, s.BorderWidth(0), s.Background(s.Transparent))
	mainButton  = s.Of(button, s.BorderWidth(0), s.Background(accent), s.TextColor(surface),
		s.Hover(s.Background(s.Hex("#1a523a"))), s.Pressed(s.Background(hero)))
	heroTitle   = s.Of(s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(heroText))
	heroHint    = s.Of(s.FontSize(13), s.TextColor(heroMuted))
	heroPrimary = s.Of(button, s.Height(40), s.PaddingX(16), s.BorderWidth(0),
		s.Background(s.Hex("#f0faed")), s.TextColor(hero),
		s.Hover(s.Background(s.Hex("#dbeedc"))), s.Pressed(s.Background(s.Hex("#c5e3c6"))))
	heroSecondary = s.Of(button, s.Height(40), s.PaddingX(15), s.Background(hero),
		s.TextColor(heroText), s.BorderColor(s.Hex("#62917a")),
		s.Hover(s.Background(heroPanel)), s.Pressed(s.Background(s.Hex("#2d5b48"))))
	heroPlain = s.Of(plainButton, s.PaddingX(8), s.TextColor(heroMuted),
		s.Hover(s.Background(heroPanel)), s.Pressed(s.Background(s.Hex("#2d5b48"))))
)

type desktop struct {
	app        *App
	window     *mygo.Window
	post       func(func())
	dialogOpen bool

	page          *ui.Signal[int]
	data          *ui.Signal[*Bootstrap]
	progress      *ui.Signal[*model.RunProgress]
	update        *ui.Signal[UpdateState]
	busy          *ui.Signal[bool]
	stopping      *ui.Signal[string]
	notice        *ui.Signal[string]
	historyID     *ui.Signal[string]
	historyOpen   *ui.Signal[bool]
	stagePicker   *ui.Signal[*runengine.ResumeInfo]
	runInspector  *ui.Signal[*runDashboardTarget]
	nodeInspector *ui.Signal[*model.ProbeResult]
	nodeRetest    *ui.Signal[*desktopNodeRetest]
	licensesOpen  *ui.Signal[bool]

	publicationChanged atomic.Bool
}

func newDesktop(app *App) *desktop {
	data := app.Bootstrap()
	return &desktop{
		app: app, page: ui.NewSignal(0), data: ui.NewSignal(&data),
		progress: ui.NewSignal(data.CurrentProgress), update: ui.NewSignal(UpdateState{}),
		busy: ui.NewSignal(data.Current != ""), stopping: ui.NewSignal(""),
		notice: ui.NewSignal(data.MigrationNotice), historyID: ui.NewSignal(data.CurrentResultRunID),
		historyOpen: ui.NewSignal(false), licensesOpen: ui.NewSignal(false),
		stagePicker:   ui.NewSignal[*runengine.ResumeInfo](nil),
		runInspector:  ui.NewSignal[*runDashboardTarget](nil),
		nodeInspector: ui.NewSignal[*model.ProbeResult](nil),
		nodeRetest:    ui.NewSignal[*desktopNodeRetest](nil),
	}
}

func (d *desktop) open() {
	d.window = mygo.NewWindow(mygo.WindowOptions{
		Title: "CF Node Bench", Width: 1120, Height: 780, MinWidth: 880, MinHeight: 620,
		Content: ui.View(d.view),
	})
	_ = d.window.SetIcon(appIcon)
	d.window.OnFileDrop(func(event *mygo.FileDropEvent) {
		d.startFiles(event.Paths)
	})
	d.app.onComplete = func(summary model.RunSummary, err error) {
		d.post(func() {
			d.refresh()
			d.busy.Set(false)
			d.stopping.Set("")
			d.progress.Set(nil)
			d.window.SetProgressBar(mygo.ProgressBar{})
			if d.data.Peek().CurrentResultRunID == summary.RunID {
				d.historyID.Set(summary.RunID)
			}
			if err != nil {
				d.report("保存测速结果失败", err)
			} else if summary.CheckpointWarning != "" {
				d.notice.Set(summary.CheckpointWarning)
			}
		})
	}
	d.app.onPublication = func() { d.publicationChanged.Store(true) }
	d.update.Set(d.app.UpdateStatus())
	go d.trackProgress()
}

func (d *desktop) trackProgress() {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var previous *model.RunProgress
	var lastUpdate UpdateState
	for {
		select {
		case <-d.app.appContext().Done():
			return
		case <-ticker.C:
			_, progress := d.app.manager.Snapshot()
			update := d.app.UpdateStatus()
			publication := d.publicationChanged.Swap(false)
			if progress == previous && update == lastUpdate && !publication {
				continue
			}
			previous, lastUpdate = progress, update
			d.post(func() {
				d.update.Set(update)
				if publication {
					data := *d.data.Peek()
					data.History = d.app.store.History()
					d.data.Set(&data)
				}
				id, current := d.app.manager.Snapshot()
				if !d.busy.Peek() || progress == nil || progress.RunID != id || current == nil {
					return
				}
				d.progress.Set(progress)
				d.setTaskbar(taskbarProgressFor(*progress))
			})
		}
	}
}

func (d *desktop) setTaskbar(progress taskbarProgress) {
	var bar mygo.ProgressBar
	switch progress.state {
	case taskbarNormal:
		bar = mygo.ProgressBar{State: mygo.ProgressNormal, Value: float64(progress.percent) / 100}
	case taskbarIndeterminate:
		bar.State = mygo.ProgressIndeterminate
	}
	d.window.SetProgressBar(bar)
}

func (d *desktop) refresh() {
	data := d.app.Bootstrap()
	d.data.Set(&data)
}

func (d *desktop) report(action string, err error) {
	d.notice.Set(action + "：" + err.Error())
}

func (d *desktop) start(action func() (string, error)) {
	if d.busy.Peek() {
		return
	}
	d.busy.Set(true)
	d.stagePicker.Set(nil)
	d.page.Set(0)
	d.notice.Set("")
	d.setTaskbar(taskbarProgress{state: taskbarIndeterminate})
	go func() {
		if _, err := action(); err != nil {
			d.post(func() {
				d.busy.Set(false)
				d.window.SetProgressBar(mygo.ProgressBar{})
				d.refresh()
				d.report("启动测速失败", err)
			})
		}
	}()
}

func (d *desktop) startFiles(paths []string) {
	if len(paths) > 0 {
		d.start(func() (string, error) { return d.app.StartLocalFiles(paths) })
	}
}

func (d *desktop) chooseLocal() {
	if d.dialogOpen {
		return
	}
	d.dialogOpen = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.window, Title: "选择节点文件", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "节点文件", Extensions: []string{"csv", "txt", "json"}}},
		})
		d.post(func() {
			d.dialogOpen = false
			if err != nil {
				d.report("打开文件失败", err)
				return
			}
			d.startFiles(paths)
		})
	}()
}

func (d *desktop) resume(option runengine.ResumeOption, continuation bool) {
	if !option.Available {
		return
	}
	request := runengine.StartRequest{
		StartStage: option.Stage, BaseRunID: d.data.Peek().Resume.BaseRunID,
		ContinueBandwidth: continuation, AllowStaleCheckpoint: len(option.Warnings) > 0,
	}
	start := func() { d.start(func() (string, error) { return d.app.StartRun(request) }) }
	if len(option.Warnings) > 0 {
		d.confirm("使用上次的测速数据？", strings.Join(option.Warnings, "\n"), "继续", start)
	} else {
		start()
	}
}

func (d *desktop) message(options mygo.MessageOptions, done func(int)) {
	if d.dialogOpen {
		return
	}
	d.dialogOpen = true
	options.Parent = d.window
	go func() {
		result, err := mygo.Dialog.Message(options)
		d.post(func() {
			d.dialogOpen = false
			if err != nil {
				d.report("打开对话框失败", err)
			} else if done != nil {
				done(result.Button)
			}
		})
	}()
}

func (d *desktop) confirm(title, detail, action string, accepted func()) {
	d.message(mygo.MessageOptions{
		Title: title, Message: title, Detail: detail, Buttons: []string{"返回", action},
	}, func(button int) {
		if button == 1 {
			accepted()
		}
	})
}

func (d *desktop) pause() {
	if d.app.SaveBandwidthAndStop() {
		d.stopping.Set("正在保存进度…")
	}
}

func (d *desktop) cancel() {
	buttons := []string{"返回", "取消测速"}
	progress := d.progress.Peek()
	keep := progress != nil && progress.AvailableResults > 0
	detail := "结束本轮测速。"
	if keep {
		buttons = []string{"返回", "保留已通过节点", "丢弃本轮结果"}
		detail = "结束本轮测速。可以把已通过的节点保存为部分结果。"
	}
	d.message(mygo.MessageOptions{
		Title: "取消测速", Message: "结束本轮测速？", Detail: detail, Buttons: buttons,
	}, func(button int) {
		if button > 0 && d.app.CancelRunWithResults(keep && button == 1) {
			d.stopping.Set("正在结束测速…")
		}
	})
}

func (d *desktop) view() {
	ui.Current().SetTheme(ui.LightTheme().WithAccent(accent))
	d.post = ui.Current().Post
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(canvas)).Children(func() {
		d.navigation()
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(26, 32), s.Gap(18)).Children(func() {
			ui.Show(func() bool { return d.notice.Get() != "" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Background(tint), s.Radius(8), s.Padding(6, 12), s.Gap(8)).Children(func() {
					ui.Text(d.notice).Style(quiet, s.Grow(1), s.MinWidth(0))
					ui.Button("关闭提示").Style(plainButton).OnClick(func() { d.notice.Set("") })
				})
			})
			ui.TabPanels(d.page, d.workbench, d.sourcesView, d.settingsView, d.publishView, d.updateView).
				Style(s.Width(s.Fill), s.Gap(18))
		})
	})
	ui.DialogFor(d.stagePicker, d.stageDialog)
	ui.Dialog(d.historyOpen, d.historyDialog)
	ui.DialogFor(d.runInspector, d.runDetailsDialog)
	ui.DialogFor(d.nodeInspector, d.nodeDetailsDialog)
	ui.Dialog(d.licensesOpen, d.licensesDialog)
}

func (d *desktop) navigation() {
	ui.Row().Style(s.Width(s.Fill), s.Height(58), s.Shrink(0), s.Background(surface), s.PaddingX(32), s.Gap(20)).Children(func() {
		ui.Text("CF Node Bench").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(ink))
		ui.Box().Style(s.Width(1), s.Height(22), s.Background(line))
		tabs := ui.TabsBase(d.page)
		tabs.List.Label("主导航").Style(s.Direction(s.Horizontal), s.Height(s.Fill), s.Grow(1), s.Gap(4)).Children(func() {
			for page, name := range []string{"节点测速", "在线数据源", "测速设置", "结果发布", "应用与更新"} {
				if page == 4 {
					ui.Spacer()
				}
				tabs.Tab().Label(name).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Height(s.Fill), s.PaddingX(13), s.TextColor(muted),
					s.Hover(s.Background(canvas)), s.Checked(s.TextColor(accent), s.FontWeight(s.Semibold))).
					Children(func() {
						ui.Text(name).AccessHidden(true)
						ui.Show(func() bool { return d.page.Get() == page }, func() {
							ui.Box().Style(s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(0),
								s.Height(2), s.Radius(1), s.Background(accent))
						})
					})
			}
		})
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Shrink(0), s.Background(line))
}

func (d *desktop) workbench() {
	ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.MinHeight(194), s.Align(s.Stretch),
		s.Padding(22, 24), s.Gap(24), s.Background(hero), s.Radius(14)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Show(d.busy, func() {
				ui.Show(func() bool {
					retest := d.nodeRetest.Get()
					return retest != nil && retest.cancel != nil
				}, d.activeNodeRetest, d.activeRun)
			}, d.idleRun)
		})
		d.runProfile()
	})
	d.resultsView()
}

func (d *desktop) runProfile() {
	retesting := func() bool {
		retest := d.nodeRetest.Get()
		return retest != nil && retest.cancel != nil
	}
	ui.Column().Style(s.Width(208), s.Shrink(0), s.Justify(s.Center), s.Gap(14),
		s.Padding(14, 16), s.Background(heroPanel), s.Radius(9)).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text("测速协议").Style(heroHint)
			ui.Text(func() string {
				data := d.data.Get()
				if retesting() {
					for _, summary := range data.History {
						if summary.RunID == d.nodeRetest.Get().runID {
							return modeName(summary.Mode == model.ModeH3)
						}
					}
				}
				return modeName(data.Settings.RequireH3)
			}).Style(s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(heroText))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text("带宽门槛").Style(heroHint)
				ui.Text(func() string {
					if mbps := d.data.Get().Settings.MinBandwidthMbps; mbps > 0 {
						return fmt.Sprintf("%g Mbps", mbps)
					}
					return "不限"
				}).Style(s.FontWeight(s.Semibold), s.TextColor(heroText), s.NoWrap(true))
			})
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text(func() string {
					if retesting() {
						return "重测节点"
					}
					return "保留节点"
				}).Style(heroHint)
				ui.Text(func() string {
					if retesting() {
						return "1 个"
					}
					return fmt.Sprintf("%d 个", d.data.Get().Settings.FinalResultCount)
				}).
					Style(s.FontWeight(s.Semibold), s.TextColor(heroText))
			})
		})
	})
}

func (d *desktop) idleRun() {
	continuation := func() bool {
		option := d.data.Get().Resume.ContinueBandwidth
		return option != nil && option.Available
	}
	ui.Text(func() string {
		if continuation() {
			return "继续上轮测速"
		}
		return "节点测速"
	}).Style(heroTitle)
	ui.Text(func() string {
		if continuation() {
			return "带宽测试进度已保存，可以接着测剩余节点。"
		}
		return "使用在线数据源，或拖入 CSV、TXT、JSON 节点文件。"
	}).Style(heroHint)
	ui.Row().Style(s.PaddingTop(6), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Show(continuation, func() {
			ui.Button("继续带宽测试").Style(heroPrimary).OnClick(func() {
				d.resume(*d.data.Peek().Resume.ContinueBandwidth, true)
			})
		})
		begin := func() {
			d.start(func() (string, error) { return d.app.StartRun(runengine.StartRequest{}) })
		}
		ui.Show(continuation, func() { ui.Button("开始在线测速").Style(heroSecondary).OnClick(begin) },
			func() { ui.Button("开始在线测速").Style(heroPrimary).OnClick(begin) })
		ui.Button("选择本地文件…").Style(heroSecondary).OnClick(d.chooseLocal)
		ui.Show(func() bool { return len(d.data.Get().Resume.Options) > 0 }, func() {
			ui.Button("从指定阶段重测…").Style(heroPlain).OnClick(func() {
				info := d.data.Peek().Resume
				if len(info.Options) > 0 {
					d.stagePicker.Set(&info)
				}
			})
		})
	})
}

func (d *desktop) activeRun() {
	stage := func() model.StageProgress { return activeStage(d.progress.Get()) }
	ui.Text(func() string { return stageName(stage().Name) }).Style(heroTitle)
	ui.Text(func() string {
		if message := d.stopping.Get(); message != "" {
			return message
		}
		return stageDescription(d.progress.Get())
	}).Style(heroHint)
	ui.Show(func() bool { return stageFraction(stage()) >= 0 }, func() {
		ui.ProgressBar(func() float64 { return max(0, stageFraction(stage())) }).
			Style(s.Width(s.Fill), s.MaxWidth(440), s.Height(6), s.Background(s.Hex("#3d6555")), s.TextColor(s.Hex("#bde7b8")))
	})
	ui.Row().Style(s.PaddingTop(4), s.Gap(8)).Children(func() {
		ui.Button("打开测速看板").Style(heroPrimary).
			Disabled(func() bool { return d.progress.Get() == nil }).OnClick(d.openLiveDashboard)
		ui.Show(func() bool { return stage().Name == runengine.StageBandwidth }, func() {
			ui.Button("暂停").Style(heroSecondary).Disabled(func() bool { return d.stopping.Get() != "" }).OnClick(d.pause)
		})
		ui.Button("取消测速…").Style(heroPlain).
			Disabled(func() bool { return d.stopping.Get() != "" || d.progress.Get() == nil }).OnClick(d.cancel)
	})
}

func activeStage(progress *model.RunProgress) model.StageProgress {
	if progress != nil {
		for i := len(progress.Stages) - 1; i >= 0; i-- {
			if progress.Stages[i].State == "running" {
				return progress.Stages[i]
			}
		}
	}
	return model.StageProgress{}
}

func stageFraction(stage model.StageProgress) float64 {
	if queue := stage.Queue; queue != nil && queue.Target > 0 {
		return min(.99, float64(queue.Passed)/float64(queue.Target))
	}
	if stage.AttemptsTotal > 0 {
		return min(1, float64(stage.AttemptsCompleted+stage.AttemptsSkipped)/float64(stage.AttemptsTotal))
	}
	if stage.Input > 0 && stage.Name != "source" {
		return min(1, float64(stage.Passed+stage.Failed)/float64(stage.Input))
	}
	return -1
}

func stageDescription(progress *model.RunProgress) string {
	stage := activeStage(progress)
	if queue := stage.Queue; queue != nil {
		return fmt.Sprintf("新节点通过 %d / %d · 正在测 %d · 待测 %d · 已有 %d 个可用结果",
			queue.Passed, queue.Target, queue.Active, queue.Pending, progress.AvailableResults)
	}
	if progress != nil && progress.Message != "" {
		return progress.Message
	}
	if stage.Input > 0 {
		return fmt.Sprintf("共 %d 个候选 · 通过 %d · 未通过 %d", stage.Input, stage.Passed, stage.Failed)
	}
	return "正在准备候选节点和测速参数。"
}

func stageName(stage string) string {
	switch stage {
	case "source":
		return "读取数据源"
	case "filter":
		return "筛选候选节点"
	case "dns":
		return "域名解析"
	case "tcp":
		return "TCP 连接探测"
	case "https":
		return "HTTPS 请求测试"
	case "quic":
		return "QUIC 握手探测"
	case "http3":
		return "HTTP/3 请求测试"
	case "retained":
		return "复检上轮节点"
	case "download_check":
		return "检查下载地址"
	case "bandwidth":
		return "带宽测试"
	case "ranking":
		return "计算评分"
	default:
		return "准备测速"
	}
}

func modeName(h3 bool) string {
	if h3 {
		return "HTTP/3"
	}
	return "TCP / HTTPS"
}

func heading(title, description string) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(title).Style(pageTitle)
		ui.Text(description).Style(quiet)
	})
}

func scrollForm(content func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.PaddingRight(4), s.PaddingBottom(12)).Children(content)
	})
}
