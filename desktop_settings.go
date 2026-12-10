package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/config"
)

type formField struct {
	label string
	value *ui.Signal[string]
	read  func(string) error
}

func textField(label string, value *string) formField {
	return formField{label, ui.NewSignal(*value), func(raw string) error {
		*value = strings.TrimSpace(raw)
		return nil
	}}
}

func intField(label string, value *int) formField {
	return formField{label, ui.NewSignal(strconv.Itoa(*value)), func(raw string) error {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("%s需要整数", label)
		}
		*value = n
		return nil
	}}
}

func floatField(label string, value *float64, factor float64) formField {
	return formField{label, ui.NewSignal(strconv.FormatFloat(*value*factor, 'f', -1, 64)), func(raw string) error {
		n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return fmt.Errorf("%s需要有效数字", label)
		}
		*value = n / factor
		return nil
	}}
}

func (field formField) input() {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(7)).Children(func() {
		ui.Text(field.label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(ink))
		ui.TextInput(field.value).Style(s.Width(s.Fill), s.Height(36), s.Background(canvas), s.BorderColor(line), s.Radius(7))
	})
}

func readFields(groups ...[]formField) error {
	for _, group := range groups {
		for _, field := range group {
			if err := field.read(field.value.Peek()); err != nil {
				return err
			}
		}
	}
	return nil
}

func formSection(title, hint string, content func()) {
	ui.Column().Style(panel).Children(func() {
		if title != "" {
			ui.Text(title).Style(sectionTitle)
		}
		if hint != "" {
			ui.Text(hint).Style(quiet)
		}
		content()
	})
}

func formGrid(columns int, fields ...formField) {
	for len(fields) > 0 {
		count := min(columns, len(fields))
		row := fields[:count]
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(18)).Children(func() {
			for _, field := range row {
				field.input()
			}
			for i := count; i < columns; i++ {
				ui.Box().Style(s.Grow(1), s.Basis(0))
			}
		})
		fields = fields[count:]
	}
}

func (d *desktop) settingsView() {
	draft := d.data.Peek().Settings
	tab := ui.NewSignal(0)
	h3 := ui.NewSignal(draft.RequireH3)
	retest := ui.NewSignal(draft.RetainPreviousResults)
	checking := ui.NewSignal(false)
	downloadMB := float64(draft.MaxDownloadBytes) / (1024 * 1024)
	ports := make([]string, len(draft.AllowedPorts))
	for i, port := range draft.AllowedPorts {
		ports[i] = strconv.Itoa(port)
	}
	portText := strings.Join(ports, ", ")
	allowed, blocked := strings.Join(draft.AllowedCountries, ", "), strings.Join(draft.BlockedCountries, ", ")

	goals := []formField{
		floatField("最低节点带宽 (Mbps)", &draft.MinBandwidthMbps, 1),
		floatField("本机线路带宽 (Mbps)", &draft.LineBandwidthMbps, 1),
		intField("最终保留节点数", &draft.FinalResultCount),
		intField("带宽测试目标通过数", &draft.BandwidthCandidates),
	}
	tcp := []formField{
		textField("普通测速下载地址", &draft.BandwidthTestURL),
		intField("TCP 连接超时 (ms)", &draft.ConnectTimeoutMS),
		intField("HTTPS 请求超时 (ms)", &draft.RequestTimeoutMS),
	}
	quic := []formField{
		textField("HTTP/3 下载地址", &draft.H3BandwidthTestURL),
		textField("HTTP/3 验证域名", &draft.VerificationHost),
		intField("QUIC 握手超时 (ms)", &draft.H3ConnectTimeoutMS),
		intField("HTTP/3 请求超时 (ms)", &draft.H3RequestTimeoutMS),
	}
	filter := []formField{
		textField("允许端口", &portText),
		textField("仅包含这些地区", &allowed),
		textField("排除这些地区", &blocked),
	}
	probes := []formField{
		intField("连接探测并发", &draft.ConnectionConcurrency),
		intField("HTTP 请求并发", &draft.HTTPConcurrency),
		intField("带宽下载并发", &draft.BandwidthConcurrency),
		intField("单节点连接探测次数", &draft.ConnectionProbeCount),
		intField("单节点 HTTP 请求次数", &draft.HTTPProbeCount),
		intField("每批 HTTP 候选节点数", &draft.HTTPCandidateCount),
		floatField("连接最低成功率 (%)", &draft.ConnectionMinSuccessRate, 100),
		floatField("HTTP 最低成功率 (%)", &draft.HTTPMinSuccessRate, 100),
		intField("带宽测试时限 (ms)", &draft.BandwidthTimeoutMS),
		floatField("单节点下载上限 (MiB)", &downloadMB, 1),
		intField("数据源请求超时 (ms)", &draft.SourceTimeoutMS),
		intField("数据源请求失败重试次数", &draft.SourceRetries),
	}
	weights := []formField{
		intField("带宽", &draft.ScoreWeights.Bandwidth), intField("HTTP 延迟", &draft.ScoreWeights.HTTP),
		intField("连接延迟", &draft.ScoreWeights.Connection), intField("可用性", &draft.ScoreWeights.Reliability),
		intField("抖动", &draft.ScoreWeights.Jitter),
	}

	settings := func() (config.Settings, error) {
		if err := readFields(goals, tcp, quic, filter, probes, weights); err != nil {
			return draft, err
		}
		draft.RequireH3 = h3.Peek()
		draft.RetainPreviousResults = retest.Peek()
		draft.AllowedCountries, draft.BlockedCountries = splitFilter(allowed), splitFilter(blocked)
		draft.AllowedPorts = nil
		for _, token := range splitFilter(portText) {
			port, err := strconv.Atoi(token)
			if err != nil {
				return draft, fmt.Errorf("无法读取端口 %s", token)
			}
			draft.AllowedPorts = append(draft.AllowedPorts, port)
		}
		if downloadMB < 0.0625 || downloadMB > 1024 {
			return draft, fmt.Errorf("单节点下载上限须在 0.0625 到 1024 MiB 之间")
		}
		draft.MaxDownloadBytes = int64(math.Round(downloadMB * 1024 * 1024))
		draft.Normalize()
		return draft, draft.Validate()
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		heading("测速设置", "选择测速协议和节点达标条件。")
		ui.Spacer()
		ui.Button("保存测速设置").Style(mainButton).Disabled(d.busy).OnClick(func() {
			values, err := settings()
			if err == nil {
				err = d.app.SaveSettings(values)
			}
			if err != nil {
				d.report("保存设置失败", err)
				return
			}
			d.refresh()
			d.notice.Set("已保存测速设置。")
		})
	})
	ui.Tabs(tab, "常用", "节点筛选", "测试地址", "高级")
	scrollForm(func() {
		ui.DynamicOn(tab.Get, func(index int) {
			switch index {
			case 1:
				formSection("端口与地区", "使用逗号或空格分隔。地区填写两字母代码，如 US、JP。留空表示不限。", func() {
					formGrid(1, filter[:1]...)
					formGrid(2, filter[1:]...)
				})
				formSection("上轮结果", "", func() {
					ui.Checkbox(retest, "每轮测速复检上轮通过的节点")
				})
			case 2:
				formSection("下载地址与超时", "显示当前设置所选协议使用的地址及超时。", func() {
					ui.Show(h3, func() {
						formGrid(1, quic[:2]...)
						formGrid(2, quic[2:]...)
					}, func() {
						formGrid(1, tcp[:1]...)
						formGrid(2, tcp[1:]...)
					})
					ui.Row().Children(func() {
						ui.Button("试测下载地址").Style(button).Disabled(func() bool { return d.busy.Get() || checking.Get() }).OnClick(func() {
							values, err := settings()
							if err != nil {
								d.report("试测失败", err)
								return
							}
							checking.Set(true)
							go func() {
								result, err := d.app.TestDownloadAddress(values)
								d.post(func() {
									checking.Set(false)
									if err != nil {
										d.report("试测失败", err)
										return
									}
									d.notice.Set(fmt.Sprintf("%s · %d / %d 个候选可下载。%s", result.Host, result.Passed,
										result.Sampled, failureCounts(result.Failures)))
								})
							}()
						})
					})
				})
			case 3:
				formSection("探测参数", "并发会影响测速时间和本机线路占用。", func() { formGrid(3, probes...) })
				formSection("综合评分权重", "五项权重合计须为 100。", func() { formGrid(3, weights...) })
			default:
				formSection("测速协议", "", func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
						ui.Switch(h3, "使用 HTTP/3")
						ui.Text("关闭时使用 TCP 和 HTTPS。").Style(quiet)
					})
				})
				formSection("带宽与保留数量", "最低带宽填 0 表示不限。本机线路带宽未知时可填 0。", func() {
					formGrid(2, goals...)
				})
			}
		})
	})
}

func splitFilter(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
}
