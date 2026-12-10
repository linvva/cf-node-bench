package main

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/linvva/cf-node-bench/internal/model"
	"github.com/linvva/cf-node-bench/internal/publish"
)

const releasesURL = "https://github.com/linvva/cf-node-bench/releases"

func (d *desktop) openReleases() {
	if err := mygo.Shell.OpenExternal(releasesURL); err != nil {
		d.report("打开发布页失败", err)
	}
}

type publishForm struct {
	id          string
	title       string
	common      []formField
	normal      []formField
	h3          []formField
	enabled     *ui.Signal[bool]
	more        func()
	credentials []credentialField
}

type credentialField struct {
	id    string
	label string
	value *ui.Signal[string]
	saved *ui.Signal[bool]
}

func (d *desktop) publishView() {
	heading("结果发布", "发布已优选的节点到配置好的目标，也可以直接在测速页复制或导出。")
	request := publish.SaveRequest{Settings: d.app.store.PublishSettingsView()}
	v := &request.Settings
	tab := ui.NewSignal(0)
	operating := ui.NewSignal(false)
	h3 := ui.NewSignal(d.data.Peek().Settings.RequireH3)

	cf, gh, gist, tg := &v.Cloudflare, &v.GitHub, &v.Gist, &v.Telegram
	cfProxied := ui.NewSignal(cf.Proxied)
	delivery := ui.NewSignal(map[bool]string{true: "通过中继", false: "直接发送"}[tg.DeliveryMode == publish.TelegramDeliveryRelay])
	message := ui.NewSignal(map[bool]string{true: "摘要与节点", false: "仅摘要"}[tg.ContentMode == "details"])
	format := ui.NewSignal(map[bool]string{true: "详细", false: "精简"}[v.Output.Format == publish.OutputFormatDetailed])
	country := ui.NewSignal(v.Output.Country)
	connection := ui.NewSignal(v.Output.TCPP95)
	http := ui.NewSignal(v.Output.HTTPLatency)
	bandwidth := ui.NewSignal(v.Output.Bandwidth)
	newCredential := func(id, label string, saved bool) credentialField {
		return credentialField{id: id, label: label, saved: ui.NewSignal(saved), value: ui.NewSignal("")}
	}
	tests := []publishForm{
		{
			id: "cloudflare", title: "Cloudflare DNS", enabled: ui.NewSignal(cf.Enabled),
			credentials: []credentialField{newCredential("cloudflare", "API Token", cf.TokenConfigured)},
			common:      []formField{textField("Zone ID", &cf.ZoneID), intField("TTL (秒)", &cf.TTL)},
			normal:      []formField{textField("普通测速记录名", &cf.RecordName), textField("记录类型 (A / TXT)", &cf.RecordType)},
			h3:          []formField{textField("HTTP/3 记录名", &cf.H3.RecordName), textField("记录类型 (A / TXT)", &cf.H3.RecordType)},
			more:        func() { ui.Checkbox(cfProxied, "启用 Cloudflare 代理") },
		},
		{
			id: "github", title: "GitHub 仓库", enabled: ui.NewSignal(gh.Enabled),
			credentials: []credentialField{newCredential("github", "GitHub Token", gh.TokenConfigured)},
			common:      []formField{textField("所有者", &gh.Owner), textField("仓库名", &gh.Repository), textField("分支", &gh.Branch)},
			normal:      []formField{textField("普通测速文件路径", &gh.Path)},
			h3:          []formField{textField("HTTP/3 文件路径", &gh.H3.Path)},
		},
		{
			id: "gist", title: "GitHub Gist", enabled: ui.NewSignal(gist.Enabled),
			credentials: []credentialField{newCredential("gist", "GitHub Token", gist.TokenConfigured)},
			normal:      []formField{textField("普通测速 Gist ID", &gist.GistID), textField("普通测速文件名", &gist.Filename)},
			h3:          []formField{textField("HTTP/3 Gist ID", &gist.H3.GistID), textField("HTTP/3 文件名", &gist.H3.Filename)},
		},
		{
			id: "telegram", title: "Telegram", enabled: ui.NewSignal(tg.Enabled),
			credentials: []credentialField{newCredential("telegram", "Bot Token", tg.TokenConfigured), newCredential("telegramRelay", "中继访问密钥", tg.RelayKeyConfigured)},
			common:      []formField{textField("Chat ID", &tg.ChatID), textField("中继 URL（直接发送时留空）", &tg.RelayURL)},
			more: func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Select(delivery, []string{"直接发送", "通过中继"}).Label("投递方式")
					ui.Select(message, []string{"仅摘要", "摘要与节点"}).Label("消息内容")
				})
			},
		},
	}
	advanced := []formField{intField("请求超时 (ms)", &v.Request.TimeoutMS), intField("失败重试次数", &v.Request.MaxRetries), intField("重试间隔 (ms)", &v.Request.RetryDelayMS)}

	draft := func() (publish.SaveRequest, error) {
		for _, form := range tests {
			if err := readFields(form.common, form.normal, form.h3); err != nil {
				return request, err
			}
		}
		if err := readFields(advanced); err != nil {
			return request, err
		}
		cf.Enabled, gh.Enabled, gist.Enabled, tg.Enabled = tests[0].enabled.Peek(), tests[1].enabled.Peek(), tests[2].enabled.Peek(), tests[3].enabled.Peek()
		cf.Proxied = cfProxied.Peek()
		tg.DeliveryMode = publish.TelegramDeliveryDirect
		if delivery.Peek() == "通过中继" {
			tg.DeliveryMode = publish.TelegramDeliveryRelay
		}
		tg.ContentMode = "summary"
		if message.Peek() == "摘要与节点" {
			tg.ContentMode = "details"
		}
		v.Output = publish.OutputFields{Format: publish.OutputFormatCompact,
			Country: country.Peek(), TCPP95: connection.Peek(), HTTPLatency: http.Peek(), Bandwidth: bandwidth.Peek()}
		if format.Peek() == "详细" {
			v.Output.Format = publish.OutputFormatDetailed
		}
		request.TestMode = model.ModeTCPHTTPS
		if h3.Peek() {
			request.TestMode = model.ModeH3
		}
		request.CloudflareToken = tests[0].credentials[0].value.Peek()
		request.GitHubToken = tests[1].credentials[0].value.Peek()
		request.GistToken = tests[2].credentials[0].value.Peek()
		request.TelegramBotToken = tests[3].credentials[0].value.Peek()
		request.TelegramRelayKey = tests[3].credentials[1].value.Peek()
		return request, nil
	}

	unavailable := func() bool { return d.busy.Get() || operating.Get() }
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Tabs(tab, "发布记录", "Cloudflare", "仓库", "Gist", "Telegram", "格式")
		ui.Spacer()
		ui.Show(func() bool { return tab.Get() != 0 }, func() {
			ui.Button("保存发布设置").Style(mainButton).Disabled(unavailable).OnClick(func() {
				values, err := draft()
				if err == nil {
					var result publish.SettingsView
					result, err = d.app.SavePublishSettings(values)
					if err == nil {
						flags := []bool{result.Cloudflare.TokenConfigured, result.GitHub.TokenConfigured,
							result.Gist.TokenConfigured, result.Telegram.TokenConfigured, result.Telegram.RelayKeyConfigured}
						index := 0
						for _, form := range tests {
							for _, credential := range form.credentials {
								credential.saved.Set(flags[index])
								credential.value.Set("")
								index++
							}
						}
					}
				}
				if err != nil {
					d.report("保存发布设置失败", err)
					return
				}
				d.notice.Set("已保存发布设置。")
			})
		})
	})
	scrollForm(func() {
		ui.DynamicOn(tab.Get, func(index int) {
			switch {
			case index == 0:
				d.publicationHistory()
			case index == 5:
				formSection("输出内容", "", func() {
					ui.Select(format, []string{"精简", "详细"}).Label("输出格式")
					ui.Checkbox(country, "地区")
					ui.Checkbox(connection, "连接 P95 延迟")
					ui.Checkbox(http, "HTTP 平均延迟")
					ui.Checkbox(bandwidth, "下载带宽")
				})
				formSection("重试设置", "", func() { formGrid(3, advanced...) })
			default:
				form := tests[index-1]
				formSection(form.title, "", func() {
					ui.Checkbox(form.enabled, "测速完成后自动发布")
					formGrid(2, form.common...)
					if form.more != nil {
						form.more()
					}
					for _, credential := range form.credentials {
						d.credentialInput(credential, form.enabled, unavailable)
					}
				})
				if len(form.normal) > 0 {
					formSection("发布位置", "留空时跳过对应协议的发布。", func() {
						formGrid(2, form.normal...)
						formGrid(2, form.h3...)
					})
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					if len(form.normal) > 0 {
						ui.Checkbox(h3, "测试 HTTP/3 发布位置")
					}
					ui.Button("测试连接").Style(button).Disabled(unavailable).OnClick(func() {
						values, err := draft()
						if err != nil {
							d.report("测试发布失败", err)
							return
						}
						operating.Set(true)
						go func() {
							err := d.app.TestPublishTarget(form.id, values)
							d.post(func() {
								operating.Set(false)
								if err != nil {
									d.report("测试发布失败", err)
									return
								}
								d.notice.Set(form.title + " 连接测试成功。")
							})
						}()
					})
				})
			}
		})
	})
}

func (d *desktop) credentialInput(credential credentialField, enabled *ui.Signal[bool], unavailable func() bool) {
	ui.Column().Style(s.Gap(5)).Children(func() {
		ui.Text(credential.label).Style(quiet)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.TextInput(credential.value).Password(true).Placeholder(func() string {
				if credential.saved.Get() {
					return "已保存，留空继续使用现有凭据"
				}
				return "输入凭据"
			}).Style(s.Grow(1), s.MinWidth(0))
			ui.Show(credential.saved, func() {
				ui.Button("清除凭据…").Style(button).Disabled(unavailable).OnClick(func() {
					d.confirm("清除已保存的凭据？", credential.label+" 对应的自动发布可能停用。", "清除", func() {
						view, err := d.app.ClearPublishCredential(credential.id)
						if err != nil {
							d.report("清除凭据失败", err)
							return
						}
						credential.saved.Set(false)
						credential.value.Set("")
						switch credential.id {
						case "cloudflare":
							enabled.Set(view.Cloudflare.Enabled)
						case "github":
							enabled.Set(view.GitHub.Enabled)
						case "gist":
							enabled.Set(view.Gist.Enabled)
						default:
							enabled.Set(view.Telegram.Enabled)
						}
						d.notice.Set("已清除凭据。")
					})
				})
			})
		})
	})
}

func (d *desktop) publicationHistory() {
	ui.Dynamic(func() {
		run := d.history()
		formSection("所选测速结果", d.resultMetadata(), func() {
			if run.RunID == "" {
				return
			}
			publishNow := func(target string) {
				if err := d.app.PublishRun(run.RunID, target); err != nil {
					d.report("发布失败", err)
					return
				}
				d.notice.Set("已提交发布任务。")
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				label := "发布当前结果…"
				if len(run.Publications) > 0 {
					label = "重新发布…"
				}
				ui.Button(label).Style(mainButton).Disabled(len(run.Results) == 0 || (run.State != "completed" && !run.PartialResults)).
					OnClick(func() {
						d.confirm("发布所选测速结果？", "将使用当前保存的发布配置。", "发布", func() {
							publishNow("all")
						})
					})
			})
			for _, result := range run.Publications {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(fmt.Sprintf("%s · %s · %d 项", publicationTargetName(result.Target), publicationState(result.State), result.Items)).Style(s.Grow(1))
					ui.Button("重试…").Style(button).Disabled(result.State == "queued" || result.State == "running").OnClick(func() {
						d.confirm("重新发布？", publicationTargetName(result.Target), "发布", func() {
							publishNow(result.Target)
						})
					})
				})
				if result.Message != "" {
					ui.Text(result.Message).Style(quiet)
				}
			}
		})
	})
}

func publicationTargetName(id string) string {
	switch id {
	case "cloudflare":
		return "Cloudflare DNS"
	case "github":
		return "GitHub 仓库"
	case "gist":
		return "GitHub Gist"
	case "telegram":
		return "Telegram"
	default:
		return id
	}
}

func publicationState(state string) string {
	switch state {
	case "queued":
		return "排队中"
	case "running":
		return "发布中"
	case "succeeded":
		return "已发布"
	case "failed":
		return "发布失败"
	case "skipped":
		return "已跳过"
	default:
		return state
	}
}
