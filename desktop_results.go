package main

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
	"github.com/linvva/cf-node-bench/internal/publish"
	"github.com/linvva/cf-node-bench/internal/region"
)

const tableRowHeight = 42

func styleTable[T any, K comparable](table *ui.TableElement[T, K], lastColumn int) *ui.TableElement[T, K] {
	header := s.Hex("#edf2ee")
	table.HeaderCell(func(cell ui.Element, column int) {
		cell.Style(s.FontSize(12), s.Background(header),
			s.Hover(s.Background(tint)))
		switch column {
		case 0:
			cell.Style(s.Radius(7, 0, 0, 0))
		case lastColumn:
			cell.Style(s.Radius(0, 7, 0, 0))
		}
	})
	table.Rows.SelectionColor(s.Hex("#deeae1")).RowStyle(s.Of(
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#edf1ed")),
		s.Hover(s.Background(canvas)),
	))
	if runtime.GOOS == "windows" {
		// MyGo #3043: a deferred Windows frame can run a new wheel glide backward.
		table.OnScroll(func(event ui.ScrollEvent) bool {
			if event.Precise || event.DX != 0 || event.DY == 0 || event.Mods&ui.Shift != 0 {
				return false
			}
			return table.Rows.ScrollBy(event.DY)
		})
	}
	return table.RowHeight(tableRowHeight)
}

func (d *desktop) history() model.RunSummary {
	id := d.historyID.Get()
	for _, run := range d.data.Get().History {
		if run.RunID == id {
			return run
		}
	}
	return model.RunSummary{}
}

func (d *desktop) resultMetadata() string {
	run := d.history()
	if run.RunID == "" {
		return "完成一轮测速后，优选节点会显示在这里。"
	}
	status := runStatus(run)
	if len(run.Results) > 0 {
		status += fmt.Sprintf(" · %d 个节点", len(run.Results))
	}
	if run.WorkerHost != "" {
		status += " · " + run.WorkerHost
	}
	return status + " · " + run.FinishedAt.Local().Format("01-02 15:04")
}

func (d *desktop) resultsView() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.PaddingX(2)).Children(func() {
			ui.Text("优选结果").Style(sectionTitle)
			ui.Show(func() bool { return d.history().RunID != "" }, func() {
				ui.Text(d.resultMetadata).Style(quiet, s.MinWidth(0), s.NoWrap(true))
			})
			ui.Spacer()
			ui.Show(func() bool { return len(d.data.Get().History) > 0 }, func() {
				ui.Button("测速历史…").Style(plainButton).OnClick(d.openHistory)
			})
			ui.Show(func() bool { return d.history().RunID != "" }, func() {
				ui.Button("本轮详情…").Style(plainButton).OnClick(d.runDetails)
			})
		})
		ui.DynamicOn(func() string {
			run := d.history()
			if len(run.Results) == 0 {
				return ""
			}
			return run.RunID
		}, func(id string) {
			if id == "" {
				ui.Column().Style(panel, s.Gap(5), s.Padding(16, 20)).Children(func() {
					ui.Text(func() string {
						run := d.history()
						switch {
						case d.busy.Get():
							return "正在等待测速结果"
						case run.RunID == "":
							return "暂无测速结果"
						case run.State == "completed":
							return "本轮没有达标节点"
						case run.BandwidthSaved:
							return "已保存进度，可继续带宽测试"
						default:
							return "本轮没有可用结果"
						}
					}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(ink))
					ui.Show(func() bool { return !d.busy.Get() && d.history().RunID == "" }, func() {
						ui.Text("测速完成后，可在这里复制节点或导出 CSV。").Style(quiet)
					})
				})
				return
			}
			d.resultTable()
		})
	})
}

func (d *desktop) openHistory() {
	d.historyOpen.Set(true)
}

func (d *desktop) historyDialog(dialog ui.Element) {
	history := func() []model.RunSummary { return d.data.Get().History }
	selection := ui.NewSignal(d.historyID.Peek())
	open := func(id string) {
		d.historyID.Set(id)
		d.historyOpen.Set(false)
		d.runDetails()
	}
	dialog.Label("测速历史").Style(inspectionDialog).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("测速历史").Style(pageTitle, s.FontSize(25), s.Grow(1))
			ui.Button("查看所选").Style(mainButton).Disabled(func() bool {
				return !slices.ContainsFunc(history(), func(run model.RunSummary) bool { return run.RunID == selection.Get() })
			}).OnClick(func() { open(selection.Peek()) })
			ui.Button("关闭").Style(button).OnClick(func() { d.historyOpen.Set(false) })
		})
		columns := []ui.TableColumn{
			{Title: "时间", MinWidth: 152}, {Title: "协议", MinWidth: 126},
			{Title: "状态", MinWidth: 174}, {Title: "节点数", Width: 84, Align: s.End},
		}
		table := ui.Table(history, func(run model.RunSummary) string { return run.RunID }, columns, func(run model.RunSummary, col int) {
			values := []string{run.FinishedAt.Local().Format("2006-01-02 15:04"), modeName(run.Mode == model.ModeH3), runStatus(run), strconv.Itoa(len(run.Results))}
			ui.Text(values[col]).Style(s.TextColor(ink), s.FontFeatures("tnum"), s.SingleLine(true)).TooltipTruncated()
		}).Select(selection).OnActivate(func(run model.RunSummary) { open(run.RunID) })
		styleTable(table, len(columns)-1).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	})
}

func runStatus(run model.RunSummary) string {
	switch {
	case run.State == "running":
		return "进行中"
	case run.State == "completed":
		return "已完成"
	case run.BandwidthSaved:
		return "已暂停 · 已保存带宽进度"
	case run.PartialResults:
		return "已取消 · 部分结果"
	case run.State == "cancelled":
		return "已取消"
	default:
		return "已结束"
	}
}

func (d *desktop) resultTable() {
	query := ui.NewSignal("")
	selection := ui.NewSignal("")
	order := ui.NewSignal(ui.SortOrder{Column: "score", Descending: true})
	run := d.history()
	h3 := run.Mode == model.ModeH3
	connection, request := "TCP P95 · ms", "HTTPS 平均 · ms"
	if h3 {
		connection, request = "QUIC P95 · ms", "HTTP/3 平均 · ms"
	}
	rows := func() []model.ProbeResult { return resultRows(d.history().Results, query.Get(), order.Get()) }
	selected := func() (model.ProbeResult, bool) {
		key := selection.Get()
		for _, row := range rows() {
			if row.Candidate.Key() == key {
				return row, true
			}
		}
		return model.ProbeResult{}, false
	}
	pinned := func(item model.ProbeResult) bool {
		for _, pin := range d.data.Get().PinnedNodes {
			if model.NormalizeMode(pin.Mode) == model.NormalizeMode(run.Mode) && pin.Candidate.Key() == item.Candidate.Key() {
				return true
			}
		}
		return false
	}
	output := func() []model.ProbeResult {
		if row, ok := selected(); ok {
			return []model.ProbeResult{row}
		}
		return rows()
	}
	const panelHeightWithoutRows = 97 // Toolbar, table header, padding, gap and border.
	ui.Column().Style(panel, s.Grow(1), s.MinHeight(0), s.Padding(10, 14),
		s.Gap(8), s.MaxHeight(func() float32 {
			return panelHeightWithoutRows + float32(max(1, len(rows()))*tableRowHeight)
		})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.TextInput(query).Placeholder("筛选地址或地区").Label("筛选地址或地区").Style(s.Width(216), s.Height(34), s.Background(canvas), s.BorderColor(line))
			ui.Spacer()
			d.retestButton(func() string { return run.RunID }, func() string {
				if row, ok := selected(); ok {
					return row.Candidate.Key()
				}
				return ""
			})
			ui.Button(func() string {
				if _, ok := selected(); ok {
					return "复制所选"
				}
				return "复制列表"
			}).Style(mainButton).Disabled(func() bool { return len(rows()) == 0 }).OnClick(func() { d.copyResults(output()) })
			ui.Button("导出 CSV…").Style(button).Disabled(func() bool { return len(rows()) == 0 }).OnClick(func() { d.exportResults(run.Mode, output()) })
		})
		columns := []ui.TableColumn{
			{Title: "节点地址", ID: "address", MinWidth: 166, Sortable: true},
			{Title: "地区", ID: "country", Width: 108, Sortable: true},
			{Title: connection, ID: "connection", Width: 112, Align: s.End, Sortable: true},
			{Title: request, ID: "request", Width: 134, Align: s.End, Sortable: true},
			{Title: "带宽 · Mbps", ID: "bandwidth", Width: 122, Align: s.End, Sortable: true},
			{Title: "本轮评分", ID: "score", Width: 88, Align: s.End, Sortable: true},
			{Title: "固定", Width: 52, Align: s.Center, Fixed: true},
		}
		table := ui.Table(rows, func(row model.ProbeResult) string { return row.Candidate.Key() }, columns, func(row model.ProbeResult, col int) {
			switch col {
			case 0:
				ui.Text(row.Candidate.Key()).Style(s.FontWeight(s.Semibold), s.TextColor(ink), s.SingleLine(true))
			case 1:
				ui.Text(region.Label(row.Candidate.Country)).Style(s.TextColor(ink), s.SingleLine(true))
			case len(columns) - 1:
				d.pinButton(run.RunID, row.Candidate.Key(), func() bool { return pinned(row) })
			default:
				connection, request := resultStats(row)
				values := []string{
					latencyValue(connection.P95MS, connection.Successes),
					latencyValue(request.AverageMS, request.Successes),
					bandwidthValue(row), resultScore(row),
				}
				valueStyle := s.Of(s.TextColor(ink), s.FontFeatures("tnum"))
				if col == 5 {
					valueStyle = s.Of(valueStyle, s.FontWeight(s.Semibold), s.TextColor(accent))
					if row.Status == "failed_gate" {
						valueStyle = s.Of(valueStyle, s.TextColor(muted))
					}
				}
				ui.Text(values[col-2]).Style(valueStyle, s.SingleLine(true))
			}
		}).Sort(order).Select(selection).OnActivate(d.nodeDetails)
		styleTable(table, len(columns)-1).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(33))
		ui.Show(func() bool { return len(rows()) == 0 }, func() {
			ui.Text("没有匹配的节点").Style(quiet, s.Padding(3, 10, 6, 10))
		})
	})
}

func (d *desktop) pinButton(runID, key string, pinned func() bool) {
	action := func() string {
		if pinned() {
			return "解除固定"
		}
		return "固定节点"
	}
	ui.Button("").Style(plainButton, s.Width(30), s.Height(30), s.Padding(0),
		s.Background(func() s.Color {
			if pinned() {
				return tint
			}
			return s.Transparent
		}), s.Hover(s.Background(s.Hex("#dcebe1")))).
		Label(func() string { return action() + " " + key }).
		Tooltip(func() string {
			if d.busy.Get() {
				return "测速结束后可修改固定状态"
			}
			if pinned() {
				return "解除固定"
			}
			return "固定节点 · 后续测速会复测并保留"
		}).
		Disabled(d.busy).
		OnClick(func() {
			if _, err := d.app.SetNodePinned(runID, key, !pinned()); err != nil {
				d.report("保存固定节点失败", err)
				return
			}
			d.refresh()
		}).Children(func() {
		icon := ui.Box().Style(s.Width(17), s.Height(17)).AccessHidden(true)
		var filled bool
		color := muted
		icon.Draw(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X, r.Y
			var pin ui.Path
			pin.MoveTo(x+9.2, y+2.3).
				LineTo(x+14.7, y+7.8).
				LineTo(x+13, y+8.1).
				LineTo(x+10.7, y+10.4).
				LineTo(x+10.7, y+12.6).
				LineTo(x+9.5, y+13.8).
				LineTo(x+3.2, y+7.5).
				LineTo(x+4.4, y+6.3).
				LineTo(x+6.6, y+6.3).
				LineTo(x+8.9, y+4).
				Close()
			if filled {
				p.FillPath(&pin, color)
			}
			p.StrokePath(&pin, 1.15, color)
			p.Line(x+6.3, y+10.7, x+2.5, y+14.5, 1.35, color)
		})
		ui.Effect(func() {
			filled = pinned()
			color = muted
			if filled {
				color = accent
			}
			icon.Repaint()
		})
	})
}

func resultRows(results []model.ProbeResult, query string, order ui.SortOrder) []model.ProbeResult {
	query = strings.ToLower(strings.TrimSpace(query))
	rows := make([]model.ProbeResult, 0, len(results))
	for _, row := range results {
		search := row.Candidate.Key() + " " + row.Candidate.Country + " " + region.Label(row.Candidate.Country)
		if strings.Contains(strings.ToLower(search), query) {
			rows = append(rows, row)
		}
	}
	slices.SortStableFunc(rows, func(a, b model.ProbeResult) int {
		ac, ar := resultStats(a)
		bc, br := resultStats(b)
		var n int
		switch order.Column {
		case "address":
			n = cmp.Compare(a.Candidate.Key(), b.Candidate.Key())
		case "country":
			n = cmp.Compare(region.Label(a.Candidate.Country), region.Label(b.Candidate.Country))
		case "connection":
			n = cmp.Compare(ac.P95MS, bc.P95MS)
		case "request":
			n = cmp.Compare(ar.AverageMS, br.AverageMS)
		case "bandwidth":
			n = cmp.Compare(a.Bandwidth.Mbps, b.Bandwidth.Mbps)
		default:
			n = cmp.Compare(a.Score, b.Score)
		}
		if order.Descending {
			return -n
		}
		return n
	})
	return rows
}

func resultStats(row model.ProbeResult) (model.ProbeStats, model.ProbeStats) {
	if row.Mode == model.ModeH3 {
		return row.QUIC, row.HTTP3
	}
	return row.TCP, row.HTTPS
}

func bandwidthValue(row model.ProbeResult) string {
	if row.Bandwidth.Mbps == 0 && row.Bandwidth.Failure != "" {
		return "—"
	}
	return fmt.Sprintf("%.1f", row.Bandwidth.Mbps)
}

func resultBandwidth(row model.ProbeResult) string {
	if value := bandwidthValue(row); value != "—" {
		return value + " Mbps"
	}
	return "—"
}

func resultScore(row model.ProbeResult) string {
	if row.Status == "failed_gate" {
		return "未通过"
	}
	if !row.RetestedAt.IsZero() && row.Score == 0 && row.Parts == (model.ScoreParts{}) {
		return "—"
	}
	return fmt.Sprintf("%.1f", row.Score)
}

func latencyValue(ms float64, count int) string {
	if count == 0 && ms == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", ms)
}

func latency(ms float64, count int) string {
	if value := latencyValue(ms, count); value != "—" {
		return value + " ms"
	}
	return "—"
}

func (d *desktop) nodeDetails(row model.ProbeResult) {
	d.nodeInspector.Set(&row)
}

func (d *desktop) nodeDetailsDialog(row *model.ProbeResult, dialog ui.Element) {
	connection, request := resultStats(*row)
	dialog.Label("节点详情").Style(inspectionDialog).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text(row.Candidate.Key()).Style(pageTitle, s.FontSize(25))
				ui.Text(region.Label(row.Candidate.Country) + " · " + modeName(row.Mode == model.ModeH3)).Style(quiet)
				if !row.RetestedAt.IsZero() {
					ui.Text("最近重测 " + row.RetestedAt.Local().Format("2006-01-02 15:04:05")).Style(quiet)
				}
			})
			ui.Button("关闭").Style(button).OnClick(func() { d.nodeInspector.Set(nil) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			detailMetric(fmt.Sprintf("连接 P95 · 成功率 %.0f%%", connection.SuccessRate*100),
				func() string { return latency(connection.P95MS, connection.Successes) }, canvas)
			detailMetric(fmt.Sprintf("请求平均延迟 · 成功率 %.0f%%", request.SuccessRate*100),
				func() string { return latency(request.AverageMS, request.Successes) }, canvas)
			detailMetric("带宽", func() string { return resultBandwidth(*row) }, tint)
			detailMetric("本轮筛选评分", func() string { return resultScore(*row) }, canvas)
		})
		if failure := failureDescription(row.Bandwidth.Failure); failure != "" {
			ui.Text(failure).Style(quiet)
		}
		if len(row.Endpoints) == 0 {
			return
		}
		ui.Text("端点测量").Style(sectionTitle)
		columns := []ui.TableColumn{
			{Title: "IP 地址", MinWidth: 136},
			{Title: "QUIC P95", MinWidth: 108, Align: s.End},
			{Title: "HTTP/3 平均延迟", MinWidth: 136, Align: s.End},
			{Title: "带宽", MinWidth: 108, Align: s.End},
		}
		table := ui.Table(row.Endpoints, func(endpoint model.EndpointResult) string { return endpoint.IP }, columns,
			func(endpoint model.EndpointResult, col int) {
				values := []string{endpoint.IP, latency(endpoint.QUIC.P95MS, endpoint.QUIC.Successes),
					latency(endpoint.HTTP3.AverageMS, endpoint.HTTP3.Successes), fmt.Sprintf("%.1f Mbps", endpoint.Bandwidth.Mbps)}
				ui.Text(values[col]).Style(s.TextColor(ink), s.FontFeatures("tnum"), s.SingleLine(true)).TooltipTruncated()
			})
		styleTable(table, len(columns)-1).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	})
}

func failureCounts(failures map[model.FailureReason]int) string {
	lines := make([]string, 0, len(failures))
	for reason, count := range failures {
		if count > 0 {
			lines = append(lines, fmt.Sprintf("%s %d", failureDescription(reason), count))
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, " · ")
}

func failureDescription(reason model.FailureReason) string {
	switch reason {
	case model.FailureInvalidIP:
		return "地址格式无效"
	case model.FailureInvalidPort:
		return "端口无效"
	case model.FailureInvalidTag:
		return "节点标签无效"
	case model.FailureDNS:
		return "域名解析失败"
	case model.FailureTCP:
		return "TCP 连接失败"
	case model.FailureTLS:
		return "TLS 握手失败"
	case model.FailureCancelled:
		return "已取消的请求"
	case model.FailureDownload:
		return "下载失败"
	case model.FailureQUIC:
		return "QUIC 握手失败"
	case model.FailureProtocol:
		return "协议不符"
	case model.FailureTLSHandshakeTimeout:
		return "TLS 握手超时"
	case model.FailureQUICHandshakeTimeout:
		return "QUIC 握手超时"
	case model.FailureBandwidthBelowMin:
		return "低于带宽门槛"
	case model.FailureTimeout:
		return "请求超时"
	case model.FailureHTTPStatus:
		return "HTTP 状态码异常"
	case model.FailureCountryFiltered:
		return "地区筛除"
	case model.FailurePortFiltered:
		return "端口筛除"
	default:
		return string(reason)
	}
}

func (d *desktop) copyResults(rows []model.ProbeResult) {
	text := publish.FormatResults(rows, publish.OutputFields{
		Format: publish.OutputFormatDetailed, Country: true, HTTPLatency: true, Bandwidth: true,
	})
	if err := mygo.Clipboard.Write(transfer.TextData(strings.TrimSuffix(text, "\n"))); err != nil {
		d.report("复制失败", err)
		return
	}
	d.notice.Set(fmt.Sprintf("已复制 %d 个节点。", len(rows)))
}

func (d *desktop) exportResults(mode model.Mode, rows []model.ProbeResult) {
	if d.dialogOpen {
		return
	}
	d.dialogOpen = true
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: d.window, Title: "导出测速结果", DefaultPath: "cf-node-results.csv",
			Filters: []mygo.FileFilter{{Name: "CSV 文件", Extensions: []string{"csv"}}},
		})
		if err == nil && path != "" {
			file, openErr := os.Create(path)
			err = openErr
			if openErr == nil {
				err = errors.Join(writeResultsCSV(file, mode, rows), file.Close())
			}
		}
		d.post(func() {
			d.dialogOpen = false
			if err != nil {
				d.report("导出失败", err)
			} else if path != "" {
				d.notice.Set(fmt.Sprintf("已导出 %d 个节点。", len(rows)))
			}
		})
	}()
}

func writeResultsCSV(output io.Writer, mode model.Mode, rows []model.ProbeResult) error {
	file := csv.NewWriter(output)
	h3 := mode == model.ModeH3
	header := []string{"IP", "Port", "Country", "TCP Success", "TCP P50", "TCP P95", "HTTPS Success", "HTTP Latency", "Jitter", "Mbps", "Score", "Status"}
	if h3 {
		header = []string{"Address", "Port", "Country", "Mode", "QUIC Success", "QUIC P50", "QUIC P95", "HTTP3 Success", "HTTP3 Latency", "Jitter", "Mbps", "Score", "Status", "DNS Resolved At", "IPv4 Addresses"}
	}
	if err := file.Write(header); err != nil {
		return err
	}
	num := func(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
	for _, row := range rows {
		connection, request := resultStats(row)
		// Keep ISO codes in machine-readable CSV so it can be imported again.
		fields := []string{row.Candidate.Address(), strconv.Itoa(row.Candidate.Port), row.Candidate.Country}
		if h3 {
			fields = append(fields, string(model.ModeH3))
		}
		fields = append(fields, num(connection.SuccessRate), num(connection.P50MS), num(connection.P95MS),
			num(request.SuccessRate), num(request.AverageMS), num(request.JitterMS), num(row.Bandwidth.Mbps), num(row.Score), row.Status)
		if h3 {
			resolvedAt := ""
			if !row.ResolvedAt.IsZero() {
				resolvedAt = row.ResolvedAt.Format(time.RFC3339)
			}
			ips := make([]string, 0, len(row.Endpoints))
			for _, endpoint := range row.Endpoints {
				ips = append(ips, endpoint.IP)
			}
			if len(ips) == 0 && row.Candidate.IP != "" {
				ips = append(ips, row.Candidate.IP)
			}
			fields = append(fields, resolvedAt, strings.Join(ips, ";"))
		}
		if err := file.Write(fields); err != nil {
			return err
		}
	}
	file.Flush()
	return file.Error()
}
