package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
	runengine "github.com/linvva/cf-node-bench/internal/run"
	"github.com/linvva/cf-node-bench/internal/source"
)

func TestDesktopRunActionsFollowStage(t *testing.T) {
	d := newDesktop(testApp(t))
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()

	assertVisible := func(label string, want bool) {
		t.Helper()
		if _, got := view.AccessNamed(label); got != want {
			t.Fatalf("visible %q = %t, want %t", label, got, want)
		}
	}
	assertVisible("开始在线测速", true)
	assertVisible("选择本地文件…", true)
	assertVisible("暂停", false)
	d.busy.Set(true)
	d.progress.Set(&model.RunProgress{Stages: []model.StageProgress{{Name: runengine.StageTCP, State: "running"}}})
	assertVisible("取消测速…", true)
	assertVisible("暂停", false)

	d.progress.Set(&model.RunProgress{Stages: []model.StageProgress{{Name: runengine.StageBandwidth, State: "running"}}})
	assertVisible("暂停", true)
	assertVisible("开始在线测速", false)

	data := *d.data.Peek()
	data.Resume.ContinueBandwidth = &runengine.ResumeOption{Stage: runengine.StageBandwidth, Available: true}
	d.data.Set(&data)
	d.busy.Set(false)
	assertVisible("继续带宽测试", true)
	assertVisible("暂停", false)
}

func TestDesktopSettingsSaveFromOtherTab(t *testing.T) {
	a := testApp(t)
	d := newDesktop(a)
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()

	for _, label := range []string{"测速设置", "使用 HTTP/3", "节点筛选", "保存测速设置"} {
		if err := view.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
	if got := a.store.Settings().ProbeMode(); got != model.ModeH3 {
		t.Fatalf("saved mode = %s, want %s", got, model.ModeH3)
	}
}

func TestDesktopResultsTableSortsAndFitsFilteredRows(t *testing.T) {
	a := testApp(t)
	fast := model.Candidate{AddressType: model.AddressIPv4, IP: "192.0.2.10", Port: 443, Country: "JP"}
	slow := model.Candidate{AddressType: model.AddressIPv4, IP: "192.0.2.20", Port: 443, Country: "US"}
	if err := a.store.AddHistory(model.RunSummary{
		RunID: "table", State: "completed",
		Results: []model.ProbeResult{
			{Candidate: fast, Score: 90, Bandwidth: model.BandwidthStats{Mbps: 150}},
			{Candidate: slow, Score: 50, Bandwidth: model.BandwidthStats{Mbps: 30}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	view := ui.NewTester(newDesktop(a).view, 880, 620)
	defer view.Close()

	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	assertFirst := func(first, second model.Candidate) {
		t.Helper()
		top, topVisible := view.Find(first.Key())
		bottom, bottomVisible := view.Find(second.Key())
		if !topVisible || !bottomVisible || top.Y >= bottom.Y || bottom.Y+bottom.H > 620 {
			t.Fatalf("expected both rows to fit with %s first, got %v and %v", first.Key(), top, bottom)
		}
	}
	assertFirst(fast, slow)
	click("带宽 · Mbps")
	assertFirst(slow, fast)
	click(slow.Key())
	if _, ok := view.Find("复制所选"); !ok {
		t.Fatal("selected row did not enable copying the selected result")
	}

	click("筛选地址或地区")
	view.Type("z")
	if _, ok := view.Find("没有匹配的节点"); !ok {
		t.Fatal("the table did not show the filtered empty state")
	}
	view.Key(0, ui.KeyBackspace)
	assertFirst(slow, fast)
}

func TestDesktopPinsNodeFromResultRow(t *testing.T) {
	a := testApp(t)
	candidate := model.Candidate{AddressType: model.AddressIPv4, IP: "192.0.2.10", Port: 443}
	if err := a.store.AddHistory(model.RunSummary{
		RunID: "table", State: "completed",
		Results: []model.ProbeResult{{Candidate: candidate}},
	}); err != nil {
		t.Fatal(err)
	}

	d := newDesktop(a)
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()

	pin := "固定节点 " + candidate.Key()
	unpin := "解除固定 " + candidate.Key()
	if err := view.Click(pin); err != nil {
		t.Fatal(err)
	}
	if pins := a.store.PinnedNodes(); len(pins) != 1 || pins[0].Candidate.Key() != candidate.Key() {
		t.Fatalf("pin action saved %v", pins)
	}
	if _, ok := view.Find("复制列表"); !ok {
		t.Fatal("pin action changed the row selection")
	}

	d.busy.Set(true)
	action, ok := view.AccessNamed(unpin)
	if !ok || !action.Disabled {
		t.Fatal("pin action should be disabled during a run")
	}
	d.busy.Set(false)

	if err := view.Focus(unpin); err != nil {
		t.Fatal(err)
	}
	view.Key(0, ui.KeySpace)
	if len(a.store.PinnedNodes()) != 0 {
		t.Fatal("keyboard action did not remove the pin")
	}
	if _, ok := view.AccessNamed(pin); !ok {
		t.Fatal("pin action did not return to the unpinned state")
	}
}

func TestDesktopStagePickerShowsAvailabilityBeforeStarting(t *testing.T) {
	a := testApp(t)
	d := newDesktop(a)
	data := *d.data.Peek()
	data.Resume = runengine.ResumeInfo{
		BaseRunID: "test-run",
		Options: []runengine.ResumeOption{
			{Stage: runengine.StageTCP, Available: true, Input: 12},
			{Stage: runengine.StageHTTPS, Warnings: []string{"HTTPS 测量尚未完成"}},
			{Stage: runengine.StageRanking, Available: true, Input: 6, Warnings: []string{"网络接口或本机 IPv4 已变化"}},
		},
	}
	d.data.Set(&data)
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()

	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	checkButton := func(label string, disabled bool) {
		t.Helper()
		button, ok := view.AccessByRole(ui.RoleButton, label)
		if !ok || button.Disabled != disabled || button.Offscreen {
			t.Fatalf("unexpected button %q: %+v", label, button)
		}
	}

	click("从指定阶段重测…")
	checkButton("开始重测", false)
	click("HTTPS 请求测试")
	checkButton("开始重测", true)
	if _, ok := view.Find("HTTPS 测量尚未完成"); !ok {
		t.Fatal("missing reason for unavailable stage")
	}
	view.Key(0, ui.KeyDown)
	checkButton("重新排序", false)
	if _, ok := view.Find("网络接口或本机 IPv4 已变化"); !ok {
		t.Fatal("missing warning before reranking")
	}
	before, _ := view.AccessByRole(ui.RoleDialog, "选择重测起点")
	view.Resize(1600, 1000)
	after, _ := view.AccessByRole(ui.RoleDialog, "选择重测起点")
	if after.Bounds.W < before.Bounds.W+500 || after.Bounds.H < before.Bounds.H+250 {
		t.Fatalf("stage picker did not resize with the window: before=%+v after=%+v", before.Bounds, after.Bounds)
	}
	checkButton("重新排序", false)
	view.Key(0, ui.KeyEscape)
	if _, ok := view.AccessByRole(ui.RoleDialog, "选择重测起点"); ok {
		t.Fatal("Escape did not close the stage picker")
	}
	if d.busy.Peek() || a.manager.Current() != "" {
		t.Fatal("selecting a stage started a run without confirmation")
	}
}

func TestDesktopRunDetailsDistinguishesReusedStages(t *testing.T) {
	a := testApp(t)
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := a.store.AddHistory(model.RunSummary{
		RunID: "details", State: "completed", LocalFiles: true,
		StartedAt: start, FinishedAt: start.Add(42 * time.Second),
		Stages: []model.StageProgress{
			{Name: "filter", State: "reused", Passed: 124, Failed: 3, DurationMS: 9900},
			{Name: "bandwidth", State: "completed", Passed: 12, Failed: 4, DurationMS: 40200},
		},
		DownloadCheck: &model.DownloadCheck{Host: "speed.example.org", Sampled: 5, Passed: 4},
		Failures:      map[model.FailureReason]int{model.FailureBandwidthBelowMin: 4},
	}); err != nil {
		t.Fatal(err)
	}

	view := ui.NewTester(newDesktop(a).view, 880, 620)
	defer view.Close()
	if err := view.Click("本轮详情…"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"42.0 秒", "124", "沿用上轮", "40.2 秒", "4 / 5 通过", "低于带宽门槛"} {
		if _, ok := view.Find(label); !ok {
			t.Errorf("missing run details value %q", label)
		}
	}
	if _, ok := view.Find("9.9 秒"); ok {
		t.Error("the reused stage displayed its historical duration as current")
	}
	view.Key(0, ui.KeyEscape)
	if _, ok := view.AccessByRole(ui.RoleDialog, "测速看板"); ok {
		t.Error("Escape did not close the run details dialog")
	}
}

func TestDesktopDashboardKeepsSelectionFromLiveToFinished(t *testing.T) {
	d := newDesktop(testApp(t))
	now := time.Now()
	node := model.Candidate{AddressType: model.AddressDomain, Host: "edge.example.org", Port: 443}
	alias := model.Candidate{AddressType: model.AddressDomain, Host: "alias.example.org", Port: 443}
	download := model.NodeTest{
		Stage: "bandwidth", State: model.NodeTestRunning, StartedAt: now,
		Candidate: model.Candidate{IP: "203.0.113.21", Port: 443},
		Nodes:     []model.NodeTestTarget{{Candidate: node, EndpointCount: 1}, {Candidate: alias, EndpointCount: 1}}, MaxBytes: 20 << 20, MinMbps: 100,
	}
	d.busy.Set(true)
	prog := model.RunProgress{
		RunID: "live", StartedAt: now, Mode: model.ModeH3, State: "running",
		Stages:    []model.StageProgress{{Name: "bandwidth", State: "running", Queue: &model.StageQueue{Passed: 12, Target: 60, Pending: 18}}},
		NodeTests: []model.NodeTest{download},
	}
	d.progress.Set(&prog)
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(label string) {
		t.Helper()
		if _, ok := view.Find(label); !ok {
			t.Fatalf("missing %q among %q", label, view.Texts())
		}
	}

	click("打开测速看板")
	expect("在测端点 1 · 本批待测新节点 18 · 可用结果 0")
	click("edge.example.org:443")
	expect("端点 203.0.113.21:443")
	expect("共用端点 · 2 个节点复用")
	expectInspectionDialog(t, view, "测速看板", 880, 620)
	view.Resize(1600, 1000)
	expectInspectionDialog(t, view, "测速看板", 1600, 1000)
	expect("端点 203.0.113.21:443")

	speed := 36.5
	download.Bandwidth.Bytes, download.RecentMbps = 8<<20, &speed
	update := prog
	update.NodeTests = []model.NodeTest{download}
	d.progress.Set(&update)
	view.Frame()
	expect("已下载 8.0 / 20.0 MiB")
	expect("近 1 秒 36.5 Mbps")

	download.State, download.FinishedAt = model.NodeTestFailed, now.Add(time.Second)
	download.Bandwidth.Failure = model.FailureBandwidthBelowMin
	download.Failures = map[model.FailureReason]int{model.FailureBandwidthBelowMin: 1}
	summary := model.RunSummary{
		RunID: "live", StartedAt: now, FinishedAt: download.FinishedAt, Mode: model.ModeH3, State: "completed",
		NodeTests: []model.NodeTest{download}, Failures: download.Failures,
	}
	if err := d.app.store.AddHistory(summary); err != nil {
		t.Fatal(err)
	}
	d.refresh()
	d.busy.Set(false)
	d.progress.Set(nil)
	view.Frame()
	expect("已完成 · HTTP/3 · 在线数据源 · " + now.Local().Format("2006-01-02 15:04"))
	expect("端点 203.0.113.21:443")
	expect("低于带宽门槛")
	click("阶段与诊断")
	click("低于带宽门槛")
	expect("失败原因 · 低于带宽门槛")
	expect("edge.example.org:443")
}

func TestDesktopHistoryAndNodeDetailsFillResizedWindow(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	candidate := model.Candidate{AddressType: model.AddressDomain, Host: "edge.example.org", Port: 443}
	endpoints := make([]model.EndpointResult, 15)
	for i := range endpoints {
		endpoints[i].IP = fmt.Sprintf("203.0.113.%d", 21+i)
	}
	if err := a.store.AddHistory(model.RunSummary{
		RunID: "history", State: "completed", Mode: model.ModeH3, StartedAt: now, FinishedAt: now.Add(time.Second),
		Results: []model.ProbeResult{{
			Candidate: candidate, Status: "qualified", Endpoints: endpoints,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	view := ui.NewTester(newDesktop(a).view, 880, 620)
	defer view.Close()
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}

	click("测速历史…")
	expectInspectionDialog(t, view, "测速历史", 880, 620)
	view.Resize(1600, 1000)
	expectInspectionDialog(t, view, "测速历史", 1600, 1000)
	click("查看所选")
	if _, ok := view.AccessByRole(ui.RoleDialog, "测速历史"); ok {
		t.Fatal("history was not dismissed when opening the selected run")
	}
	expectInspectionDialog(t, view, "测速看板", 1600, 1000)
	click("入选节点")
	click(candidate.Key())
	view.Key(0, ui.KeyEnter)
	expectInspectionDialog(t, view, "节点详情", 1600, 1000)
	if last, ok := view.AccessNamed("203.0.113.35"); !ok || last.Offscreen {
		t.Fatal("the expanded endpoint table should show all 15 rows")
	}
	view.Resize(880, 620)
	expectInspectionDialog(t, view, "节点详情", 880, 620)
	if _, ok := view.Find("203.0.113.21"); !ok {
		t.Fatal("node's endpoint is missing")
	}
	if last, ok := view.AccessNamed("203.0.113.35"); ok && !last.Offscreen {
		t.Fatal("the smaller endpoint table should only show rows that fit")
	}
	view.Key(0, ui.KeyEscape)
	expectInspectionDialog(t, view, "测速看板", 880, 620)
	view.Key(0, ui.KeyEscape)
	click("应用与更新")
	click("许可证…")
	expectInspectionDialog(t, view, "许可证", 880, 620)
	view.Resize(1600, 1000)
	expectInspectionDialog(t, view, "许可证", 1600, 1000)
}

func expectInspectionDialog(t *testing.T, view *ui.Tester, title string, width, height float32) {
	t.Helper()
	dialog, ok := view.AccessByRole(ui.RoleDialog, title)
	if !ok || dialog.Bounds.W < width-80 || dialog.Bounds.H < height-80 ||
		dialog.Bounds.W >= width || dialog.Bounds.H >= height {
		t.Fatalf("%s should fill the window within its margins (%g × %g): %+v", title, width, height, dialog.Bounds)
	}
}

type desktopRetestResolver struct {
	queries chan string
	fail    chan struct{}
}

func (r desktopRetestResolver) LookupNetIP(ctx context.Context, _, host string) ([]netip.Addr, error) {
	r.queries <- host
	select {
	case <-r.fail:
		return nil, errors.New("no address")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestDesktopRetestsSelectedResultAndKeepsItOnFailureOrCancel(t *testing.T) {
	a := testApp(t)
	a.ctx = t.Context()
	resolver := desktopRetestResolver{queries: make(chan string, 2), fail: make(chan struct{}, 1)}
	a.engine.Dependencies.Resolver = resolver
	candidate := model.Candidate{AddressType: model.AddressDomain, Host: "selected.example.org", Port: 443}
	other := model.Candidate{AddressType: model.AddressDomain, Host: "other.example.org", Port: 443}
	if err := a.store.AddHistory(model.RunSummary{
		RunID: "retest", Mode: model.ModeH3, State: "completed", Results: []model.ProbeResult{
			{Candidate: candidate, Score: 90, Bandwidth: model.BandwidthStats{Mbps: 80}},
			{Candidate: other, Score: 70, Bandwidth: model.BandwidthStats{Mbps: 65}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	d := newDesktop(a)
	view := ui.NewTester(d.view, 880, 620)
	defer view.Close()
	posted := make(chan func(), 8)
	d.post = func(fn func()) { posted <- fn }
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	checkRetestButton := func(disabled bool) {
		t.Helper()
		button, ok := view.AccessByRole(ui.RoleButton, "重测选中节点")
		if !ok || button.Offscreen || button.Disabled != disabled {
			t.Fatalf("unexpected retest action: %+v", button)
		}
	}
	nextPost := func() {
		t.Helper()
		select {
		case action := <-posted:
			action()
			view.Frame()
		case <-time.After(time.Second):
			t.Fatal("the retest did not update the UI")
		}
	}
	startSelected := func() {
		t.Helper()
		checkRetestButton(true)
		click(candidate.Key())
		checkRetestButton(false)
		click("重测选中节点")
		select {
		case host := <-resolver.queries:
			if host != candidate.Host {
				t.Fatalf("retested %s, want %s", host, candidate.Host)
			}
		case <-time.After(time.Second):
			t.Fatal("historical H3 result did not start with DNS")
		}
		nextPost()
		checkRetestButton(true)
		if _, err := a.StartRun(runengine.StartRequest{}); !errors.Is(err, runengine.ErrAlreadyRunning) {
			t.Fatalf("full run started while retest was active: %v", err)
		}
	}

	startSelected()
	click("取消重测")
	nextPost()
	if _, ok := view.Find(candidate.Key() + " · 重测已取消"); !ok {
		t.Fatal("missing cancellation message")
	}
	checkRetestButton(false)

	click("本轮详情…")
	click("入选节点")
	startSelected()
	resolver.fail <- struct{}{}
	nextPost()
	if _, ok := view.Find(candidate.Key() + " · 域名解析未通过 · 域名解析失败 1 · 保留上次测量"); !ok {
		t.Fatal("missing failed stage and reason")
	}
	summary, _ := a.store.HistoryByID("retest")
	if len(a.store.History()) != 1 || len(summary.Results) != 2 ||
		summary.Results[0].Bandwidth.Mbps != 80 || summary.Results[1].Bandwidth.Mbps != 65 || !summary.Results[0].RetestedAt.IsZero() {
		t.Fatal("the cancelled or failed retest replaced saved results")
	}
}

func TestDesktopCSVCanBeImportedAgain(t *testing.T) {
	for _, mode := range []model.Mode{model.ModeTCPHTTPS, model.ModeH3} {
		t.Run(string(mode), func(t *testing.T) {
			candidate := model.Candidate{AddressType: model.AddressIPv4, IP: "104.18.0.2", Port: 8443, Country: "JP"}
			if mode == model.ModeH3 {
				candidate = model.Candidate{AddressType: model.AddressDomain, Host: "edge.example.com", Port: 443, Country: "US"}
			}
			var output bytes.Buffer
			if err := writeResultsCSV(&output, mode, []model.ProbeResult{{Mode: mode, Candidate: candidate}}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "results.csv")
			if err := os.WriteFile(path, output.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := source.ReadLocalFiles(t.Context(), []string{path}, mode == model.ModeH3)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Candidates) != 1 || result.Candidates[0].Key() != candidate.Key() || result.Candidates[0].Country != candidate.Country {
				t.Fatalf("CSV re-import gave %+v, want %+v", result.Candidates, candidate)
			}
		})
	}
}
