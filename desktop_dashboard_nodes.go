package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
	"github.com/linvva/cf-node-bench/internal/region"
)

const (
	dashboardAll = iota
	dashboardActive
	dashboardRecent
	dashboardFailed
)

type dashboardFilter struct {
	stage  string
	reason model.FailureReason
}

type dashboardNodeKey struct{ stage, address string }

type dashboardNode struct {
	key       dashboardNodeKey
	candidate model.Candidate
	endpoints int
	tests     []model.NodeTest
}

func groupDashboardNodes(tests []model.NodeTest) []dashboardNode {
	var rows []dashboardNode
	indices := map[dashboardNodeKey]int{}
	for _, test := range tests {
		nodes := test.Nodes
		if len(nodes) == 0 {
			nodes = []model.NodeTestTarget{{Candidate: test.Candidate}}
		}
		for _, node := range nodes {
			key := dashboardNodeKey{test.Stage, node.Candidate.Key()}
			i, exists := indices[key]
			if !exists {
				i = len(rows)
				indices[key] = i
				rows = append(rows, dashboardNode{key: key, candidate: node.Candidate, endpoints: node.EndpointCount})
			}
			if !slices.ContainsFunc(rows[i].tests, func(previous model.NodeTest) bool {
				return previous.Candidate.Key() == test.Candidate.Key()
			}) {
				rows[i].tests = append(rows[i].tests, test)
			}
		}
	}
	return rows
}

func (row dashboardNode) hasState(state model.NodeTestState) bool {
	return slices.ContainsFunc(row.tests, func(test model.NodeTest) bool { return test.State == state })
}

func (row dashboardNode) hasFailure(reason model.FailureReason) bool {
	return slices.ContainsFunc(row.tests, func(test model.NodeTest) bool { return test.Failures[reason] > 0 })
}

func (row dashboardNode) matchesAddress(query string) bool {
	if strings.Contains(strings.ToLower(row.key.address), query) {
		return true
	}
	for _, test := range row.tests {
		if strings.Contains(strings.ToLower(test.Candidate.Key()), query) {
			return true
		}
		for _, ip := range test.ResolvedIPs {
			if strings.Contains(ip, query) {
				return true
			}
		}
	}
	return false
}

func dashboardNodeTable(run func() model.RunSummary, filter *ui.Signal[dashboardFilter]) {
	query := ui.NewSignal("")
	scope := ui.NewSignal(dashboardAll)
	selection := ui.NewSignal(dashboardNodeKey{})
	groups := ui.NewMemoFunc(func() []dashboardNode { return groupDashboardNodes(run().NodeTests) }, nil)
	selected := func() dashboardNode {
		key := selection.Get()
		for _, row := range groups.Get() {
			if row.key == key {
				return row
			}
		}
		return dashboardNode{}
	}
	rows := func() []dashboardNode {
		current, kind := filter.Get(), scope.Get()
		query := strings.ToLower(strings.TrimSpace(query.Get()))
		var visible []dashboardNode
		for _, row := range groups.Get() {
			if current.stage != "" && row.key.stage != current.stage || current.reason != "" && !row.hasFailure(current.reason) {
				continue
			}
			switch kind {
			case dashboardActive:
				if !row.hasState(model.NodeTestRunning) {
					continue
				}
			case dashboardRecent:
				if row.hasState(model.NodeTestRunning) {
					continue
				}
			case dashboardFailed:
				if !row.hasState(model.NodeTestFailed) {
					continue
				}
			}
			if row.matchesAddress(query) {
				visible = append(visible, row)
			}
		}
		return visible
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(9)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Segmented(scope, "全部", "在测", "最近完成", "未通过").Label("节点状态筛选")
			ui.Spacer()
			ui.TextInput(query).Placeholder("查找域名或 IP").Label("查找域名或 IP").
				Style(s.Width(190), s.Height(34), s.Background(canvas), s.BorderColor(line))
		})
		ui.Show(func() bool { return filter.Get() != (dashboardFilter{}) }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					f := filter.Get()
					if f.reason != "" {
						return "失败原因 · " + failureDescription(f.reason)
					}
					return "阶段 · " + stageName(f.stage)
				}).Style(quiet)
				ui.Button("清除筛选").Style(plainButton, s.Height(27)).OnClick(func() { filter.Set(dashboardFilter{}) })
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(line), s.Radius(8)).Children(func() {
				columns := []ui.TableColumn{
					{Title: "节点", MinWidth: 116},
					{Title: "阶段", Width: 104},
					{Title: "状态", Width: 70},
					{Title: "耗时", Width: 65, Align: s.End},
					{Title: "测量", MinWidth: 128},
				}
				table := ui.Table(rows, func(row dashboardNode) dashboardNodeKey { return row.key }, columns, func(row dashboardNode, col int) {
					test := row.tests[0]
					value, color := "", ink
					switch col {
					case 0:
						value = row.key.address
					case 1:
						value = dashboardStageName(test.Stage)
					case 2:
						value, color = row.stateLabel()
					case 3:
						value = nodeTestElapsed(test)
					case 4:
						value = dashboardMeasurement(test)
						if test.Stage == "bandwidth" && test.RecentMbps != nil {
							value = fmt.Sprintf("%.1f Mbps", *test.RecentMbps)
						}
						if row.endpoints > 1 {
							value = fmt.Sprintf("%s · %d IP", value, row.endpoints)
						}
					}
					ui.Text(value).Style(s.TextColor(color), s.FontFeatures("tnum"), s.SingleLine(true)).TooltipTruncated()
				}).Select(selection)
				styleTable(table, len(columns)-1).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
				ui.Show(func() bool { return len(rows()) == 0 }, func() {
					ui.Text(func() string {
						if len(groups.Get()) != 0 {
							return "当前筛选下没有节点记录。"
						}
						if run().State == "running" {
							return "等待本轮节点开始探测。"
						}
						return "此轮没有可查看的会话测量记录。"
					}).Style(quiet, s.Padding(8, 12))
				})
			})
			ui.ScrollView().Style(s.Width(s.Percent(30)), s.MinWidth(236), s.MaxWidth(560),
				s.Shrink(0), s.MinHeight(0), s.Background(canvas), s.Radius(8)).
				Children(func() {
					ui.Dynamic(func() { dashboardNodeDetail(selected(), run().Mode) })
				})
		})
	})
}

func (row dashboardNode) stateLabel() (string, s.Color) {
	switch {
	case row.hasState(model.NodeTestRunning):
		return "在测", accent
	case row.hasState(model.NodeTestFailed):
		return "未通过", s.Hex("#974434")
	case row.hasState(model.NodeTestInterrupted):
		return "未测完", muted
	case len(row.tests) < row.endpoints:
		return fmt.Sprintf("已测 %d/%d", len(row.tests), row.endpoints), muted
	case slices.ContainsFunc(row.tests, func(test model.NodeTest) bool { return test.Reused || len(test.Nodes) > 1 }):
		return "已复用", accent
	default:
		return "通过", accent
	}
}

func dashboardStageName(stage string) string {
	switch stage {
	case "tcp":
		return "TCP 连接"
	case "https":
		return "HTTPS 请求"
	case "quic":
		return "QUIC 握手"
	case "http3":
		return "HTTP/3 请求"
	default:
		return stageName(stage)
	}
}

func nodeTestElapsed(test model.NodeTest) string {
	if test.StartedAt.IsZero() {
		return "—"
	}
	if test.FinishedAt.IsZero() {
		return formatDetailDuration(time.Since(test.StartedAt))
	}
	return formatDetailDuration(test.FinishedAt.Sub(test.StartedAt))
}

func dashboardMeasurement(test model.NodeTest) string {
	switch test.Stage {
	case "dns":
		if len(test.ResolvedIPs) > 0 {
			return strings.Join(test.ResolvedIPs, " · ")
		}
		if test.State == model.NodeTestRunning {
			return "正在解析"
		}
	case "bandwidth":
		if test.State == model.NodeTestRunning {
			if test.RecentMbps != nil {
				return fmt.Sprintf("近 1 秒 %.1f Mbps", *test.RecentMbps)
			}
			if test.Bandwidth.TTFBMS > 0 {
				return "正在接收"
			}
			return "等待响应"
		}
		if test.Bandwidth.Mbps > 0 {
			return fmt.Sprintf("平均 %.1f Mbps", test.Bandwidth.Mbps)
		}
	default:
		if test.SampleTarget > 0 && test.State == model.NodeTestRunning {
			return fmt.Sprintf("采样 %d / %d", test.Stats.Attempts, test.SampleTarget)
		}
		if test.Stats.Successes > 0 {
			return "平均 " + latency(test.Stats.AverageMS, test.Stats.Successes)
		}
	}
	for reason := range test.Failures {
		return failureDescription(reason)
	}
	return "—"
}

func dashboardNodeDetail(row dashboardNode, mode model.Mode) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(13), s.Gap(10)).Children(func() {
		ui.Text("单节点详情").Style(sectionTitle, s.FontSize(16))
		if len(row.tests) == 0 {
			ui.Text("选择左侧节点查看测量。").Style(quiet)
			return
		}
		ui.Text(row.key.address).Style(s.FontWeight(s.Semibold), s.TextColor(ink), s.SingleLine(true)).TooltipTruncated()
		ui.Text(stageName(row.key.stage) + " · " + region.Label(row.candidate.Country)).Style(quiet)
		if row.endpoints > 1 {
			dashboardDatum(fmt.Sprintf("显示 %d / %d 个端点", len(row.tests), row.endpoints))
		}
		tests := slices.Clone(row.tests)
		slices.SortStableFunc(tests, func(a, b model.NodeTest) int {
			return cmp.Compare(a.Candidate.Key(), b.Candidate.Key())
		})
		for _, test := range tests {
			dashboardEndpointDetail(test, row.candidate, mode)
		}
	})
}

func dashboardEndpointDetail(test model.NodeTest, candidate model.Candidate, mode model.Mode) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.PaddingTop(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(line)).Children(func() {
		if test.Candidate.Key() != candidate.Key() {
			dashboardDatum("端点 " + test.Candidate.Key())
			switch test.State {
			case model.NodeTestPassed:
				dashboardDatum("端点通过")
			case model.NodeTestFailed:
				dashboardDatum("端点未通过")
			}
		}
		switch {
		case test.Reused:
			dashboardDatum("复用已有测量")
		case len(test.Nodes) > 1:
			dashboardDatum(fmt.Sprintf("共用端点 · %d 个节点复用", len(test.Nodes)))
		}
		if test.Stage != "dns" || len(test.ResolvedIPs) == 0 {
			dashboardDatum(dashboardMeasurement(test))
		}
		switch test.Stage {
		case "dns":
			for _, ip := range test.ResolvedIPs {
				dashboardDatum(ip)
			}
		case "bandwidth":
			dashboardDatum(fmt.Sprintf("已下载 %.1f / %.1f MiB", float64(test.Bandwidth.Bytes)/(1<<20), float64(test.MaxBytes)/(1<<20)))
			if test.Bandwidth.TTFBMS > 0 {
				dashboardDatum(fmt.Sprintf("首字节 %.1f ms", test.Bandwidth.TTFBMS))
			}
			if test.MinMbps > 0 {
				dashboardDatum(fmt.Sprintf("带宽门槛 %.1f Mbps", test.MinMbps))
			}
		default:
			dashboardDatum(fmt.Sprintf("已采样 %d / %d · 成功 %d", test.Stats.Attempts, test.SampleTarget, test.Stats.Successes))
			if test.Stats.Successes > 0 {
				dashboardDatum("平均延迟 " + latency(test.Stats.AverageMS, test.Stats.Successes))
			}
			if test.State != model.NodeTestRunning {
				dashboardDatum(fmt.Sprintf("成功率 %.0f%% · 门槛 %.0f%%", test.Stats.SuccessRate*100, test.MinSuccess*100))
			}
		}
		if test.State == model.NodeTestInterrupted {
			dashboardDatum("本次未测完")
		} else {
			failures := failureCounts(test.Stats.Failures)
			if failures == "" && (test.Stage == "bandwidth" && test.Bandwidth.Mbps > 0) {
				failures = failureCounts(test.Failures)
			}
			if failures != "" {
				dashboardDatum(failures)
			}
		}
		connection, request := "TCP", "HTTPS"
		if mode == model.ModeH3 {
			connection, request = "QUIC", "HTTP/3"
		}
		if test.Connection.Attempts > 0 {
			dashboardDatum(connection + " P95 · " + latency(test.Connection.P95MS, test.Connection.Successes))
		}
		if test.Request.Attempts > 0 {
			dashboardDatum(request + " 平均 · " + latency(test.Request.AverageMS, test.Request.Successes))
		}
	})
}

func dashboardDatum(value string) {
	ui.Text(value).Style(quiet, s.TextColor(ink), s.MinWidth(0))
}

func (d *desktop) dashboardResultsTable(run func() model.RunSummary) {
	rows := func() []model.ProbeResult { return run().Results }
	ui.Show(func() bool { return len(rows()) > 0 }, func() {
		selection := ui.NewSignal("")
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.PaddingBottom(8)).Children(func() {
			retest := func() *desktopNodeRetest {
				if status := d.nodeRetest.Get(); status != nil && status.runID == run().RunID {
					return status
				}
				return nil
			}
			ui.Text(func() string { return d.nodeRetestText(retest()) }).
				Style(quiet, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			ui.Show(func() bool {
				status := retest()
				return status != nil && status.cancel != nil
			}, func() { d.cancelNodeRetestButton(button) })
			d.retestButton(func() string { return run().RunID }, selection.Get)
		})
		columns := []ui.TableColumn{
			{Title: "入选节点", MinWidth: 180},
			{Title: "地区", Width: 128},
			{Title: "带宽", Width: 128, Align: s.End},
			{Title: "本轮评分", Width: 90, Align: s.End},
		}
		table := ui.Table(rows, func(row model.ProbeResult) string { return row.Candidate.Key() }, columns, func(row model.ProbeResult, col int) {
			values := []string{row.Candidate.Key(), region.Label(row.Candidate.Country), resultBandwidth(row), resultScore(row)}
			ui.Text(values[col]).Style(s.TextColor(ink), s.SingleLine(true), s.FontFeatures("tnum")).TooltipTruncated()
		}).Select(selection).OnActivate(d.nodeDetails)
		styleTable(table, len(columns)-1).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	}, func() {
		ui.Text(func() string {
			if run().State == "running" {
				return "本轮结束后显示保存的优选节点。"
			}
			return "本轮没有保存的优选节点。"
		}).Style(quiet, s.Padding(12))
	})
}
