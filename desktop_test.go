package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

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
	view.Key(0, ui.KeyEscape)
	if _, ok := view.AccessByRole(ui.RoleDialog, "选择重测起点"); ok {
		t.Fatal("Escape did not close the stage picker")
	}
	if d.busy.Peek() || a.manager.Current() != "" {
		t.Fatal("selecting a stage started a run without confirmation")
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
