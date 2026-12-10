package run

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/linvva/cf-node-bench/internal/config"
	"github.com/linvva/cf-node-bench/internal/model"
)

type NodeRetestFailure struct {
	Stage    string
	Failures map[model.FailureReason]int
}

func (f *NodeRetestFailure) Error() string { return "节点未通过重测" }

// RetestNode measures one saved candidate with the normal stage gates and no result quotas.
func (e Engine) RetestNode(ctx context.Context, settings config.Settings, candidate model.Candidate, onStage func(string)) (model.ProbeResult, error) {
	if err := ctx.Err(); err != nil {
		return model.ProbeResult{}, err
	}
	if candidate.Port < 1 || candidate.Port > 65535 {
		return model.ProbeResult{}, errors.New("节点端口无效")
	}
	if candidate.AddressType == model.AddressDomain {
		if !settings.RequireH3 || !config.ValidDomain(candidate.Host) {
			return model.ProbeResult{}, errors.New("节点域名或测速协议无效")
		}
	} else if ip, err := netip.ParseAddr(candidate.IP); err != nil || !ip.Is4() {
		return model.ProbeResult{}, errors.New("节点 IPv4 地址无效")
	}
	progress := newProgress("", time.Now(), nil)
	pipeline := stagePipeline{ctx: ctx, dependencies: e.Dependencies, settings: settings, progress: progress}
	start := func(stage string) {
		if onStage != nil && ctx.Err() == nil {
			onStage(stage)
		}
	}
	check := func(stage string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, current := range progress.snapshot() {
			if current.Name == stage && current.Passed == 0 {
				return &NodeRetestFailure{Stage: stage, Failures: current.Failures}
			}
		}
		return nil
	}

	var measured []model.ProbeResult
	if settings.RequireH3 {
		h3 := h3Pipeline{stagePipeline: pipeline, cache: make(map[string]*h3StageCache)}
		start("dns")
		measured = h3.resolve([]model.Candidate{candidate})
		if err := check("dns"); err != nil {
			return model.ProbeResult{}, err
		}
		for _, stage := range []string{StageQUIC, StageHTTP3, StageBandwidth} {
			start(stage)
			progress.start(stage, 0)
			measured = h3.probeBatch(stage, measured)
			if err := check(stage); err != nil {
				return model.ProbeResult{}, err
			}
		}
	} else {
		start(StageTCP)
		measured = pipeline.tcp([]model.Candidate{candidate})
		if err := check(StageTCP); err != nil {
			return model.ProbeResult{}, err
		}
		start(StageHTTPS)
		measured = pipeline.https(measured)
		if err := check(StageHTTPS); err != nil {
			return model.ProbeResult{}, err
		}
		start(StageBandwidth)
		measured = pipeline.bandwidth(measured, nil)
		if err := check(StageBandwidth); err != nil {
			return model.ProbeResult{}, err
		}
	}
	result := measured[0]
	result.Mode, result.Status = settings.ProbeMode(), "qualified"
	return result, nil
}
