package main

import (
	"context"
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	runengine "github.com/linvva/cf-node-bench/internal/run"
)

type desktopNodeRetest struct {
	runID   string
	node    string
	message string
	cancel  context.CancelFunc
}

func (d *desktop) retestButton(runID, selection func() string) {
	ui.Button("重测选中节点").Style(button).Disabled(func() bool {
		return d.busy.Get() || selection() == ""
	}).OnClick(func() {
		d.startNodeRetest(runID(), selection())
	})
}

func (d *desktop) startNodeRetest(runID, node string) {
	if d.busy.Peek() || runID == "" || node == "" {
		return
	}
	ctx, cancel := context.WithCancel(d.app.appContext())
	d.nodeRetest.Set(&desktopNodeRetest{runID: runID, node: node, message: "正在准备重测", cancel: cancel})
	d.notice.Set("")
	d.busy.Set(true)
	go func() {
		defer cancel()
		err := d.app.RetestNode(ctx, runID, node, func(stage string) {
			d.post(func() {
				d.nodeRetest.Set(&desktopNodeRetest{runID: runID, node: node, message: stageName(stage), cancel: cancel})
			})
		})
		d.post(func() {
			message := "测量已更新"
			if err == nil {
				d.refresh()
			} else {
				message = nodeRetestErrorText(err)
			}
			d.busy.Set(false)
			d.stopping.Set("")
			d.nodeRetest.Set(&desktopNodeRetest{runID: runID, node: node, message: message})
			d.notice.Set(node + " · " + message)
		})
	}()
}

func nodeRetestErrorText(err error) string {
	if errors.Is(err, context.Canceled) {
		return "重测已取消"
	}
	var failed *runengine.NodeRetestFailure
	if errors.As(err, &failed) {
		message := stageName(failed.Stage) + "未通过"
		if reason := failureCounts(failed.Failures); reason != "" {
			message += " · " + reason
		}
		return message + " · 保留上次测量"
	}
	return "重测失败 · " + err.Error()
}

func (d *desktop) activeNodeRetest() {
	ui.Text("正在重测节点").Style(heroTitle)
	ui.Text(func() string { return d.nodeRetestText(d.nodeRetest.Get()) }).Style(heroHint, s.SingleLine(true)).TooltipTruncated()
	d.cancelNodeRetestButton(heroSecondary)
}

func (d *desktop) nodeRetestText(retest *desktopNodeRetest) string {
	if retest == nil {
		return ""
	}
	if retest.cancel != nil {
		if message := d.stopping.Get(); message != "" {
			return retest.node + " · " + message
		}
	}
	return retest.node + " · " + retest.message
}

func (d *desktop) cancelNodeRetestButton(style s.Attr) {
	ui.Button("取消重测").Style(style).Disabled(func() bool { return d.stopping.Get() != "" }).OnClick(func() {
		if retest := d.nodeRetest.Peek(); retest != nil && retest.cancel != nil {
			d.stopping.Set("正在取消重测…")
			retest.cancel()
		}
	})
}
