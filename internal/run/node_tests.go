package run

import (
	"context"
	"slices"
	"time"

	"github.com/linvva/cf-node-bench/internal/model"
	"github.com/linvva/cf-node-bench/internal/probe"
)

const recentNodeTestLimit = 100

// nodeTests is owned by progressTracker.mu. Published records are immutable.
type nodeTests struct {
	active map[uint64]*activeNodeTest
	recent [recentNodeTestLimit]model.NodeTest
	nextID uint64
	next   int
	count  int
}

type downloadPoint struct {
	at    time.Time
	bytes int64
}

type activeNodeTest struct {
	model.NodeTest
	points []downloadPoint
}

func (p *progressTracker) startNodeTest(test model.NodeTest) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	tests := &p.nodeTests
	tests.nextID++
	test.ID = tests.nextID
	test.State = model.NodeTestRunning
	test.StartedAt = time.Now()
	if tests.active == nil {
		tests.active = make(map[uint64]*activeNodeTest)
	}
	tests.active[test.ID] = &activeNodeTest{NodeTest: test}
	return test.ID
}

func (p *progressTracker) finishNodeTest(id uint64, test model.NodeTest, passed, interrupted bool) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	tests := &p.nodeTests
	if active := tests.active[id]; active != nil {
		delete(tests.active, id)
		base := active.NodeTest
		base.Stats, base.Bandwidth, base.Failures = test.Stats, test.Bandwidth, test.Failures
		base.ResolvedIPs = test.ResolvedIPs
		test = base
	} else {
		tests.nextID++
		test.ID = tests.nextID
	}
	test.FinishedAt = time.Now()
	switch {
	case interrupted:
		test.State = model.NodeTestInterrupted
	case passed:
		test.State = model.NodeTestPassed
	default:
		test.State = model.NodeTestFailed
	}
	tests.recent[tests.next] = test
	tests.next = (tests.next + 1) % len(tests.recent)
	tests.count = min(tests.count+1, len(tests.recent))
	return test.ID
}

func (p *progressTracker) linkNodeTest(id uint64, nodes []model.NodeTestTarget) bool {
	if id == 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	tests := &p.nodeTests
	if active := tests.active[id]; active != nil {
		active.Nodes = append(slices.Clip(active.Nodes), nodes...)
		return true
	}
	for offset := range tests.count {
		index := (tests.next - 1 - offset + len(tests.recent)) % len(tests.recent)
		test := &tests.recent[index]
		if test.ID == id {
			test.Nodes = append(slices.Clip(test.Nodes), nodes...)
			return true
		}
	}
	return false
}

func (p *progressTracker) observeSamples(ctx context.Context, stage string, id uint64) (context.Context, func()) {
	var last float64
	var sampled bool
	ctx = probe.WithObserver(ctx, probe.Observer{Latency: func(ms float64) {
		last, sampled = ms, true
	}})
	return ctx, func() {
		p.mu.Lock()
		test := p.nodeTests.active[id]
		test.Stats.Attempts++
		if sampled {
			test.Stats.Successes++
			test.Stats.AverageMS += (last - test.Stats.AverageMS) / float64(test.Stats.Successes)
		}
		p.mu.Unlock()
		sampled = false
		p.attempt(stage)
	}
}

func (p *progressTracker) observeDownload(ctx context.Context, id uint64) context.Context {
	return probe.WithObserver(ctx, probe.Observer{Download: func(at time.Time, bytes int64, firstByteMS float64) {
		p.mu.Lock()
		defer p.mu.Unlock()
		test := p.nodeTests.active[id]
		test.Bandwidth.Bytes, test.Bandwidth.TTFBMS = bytes, firstByteMS
		test.points = append(test.points, downloadPoint{at, bytes})
		cutoff := at.Add(-time.Second)
		for len(test.points) > 2 && !test.points[1].at.After(cutoff) {
			test.points = test.points[1:]
		}
	}})
}

func (tests *nodeTests) snapshot(now time.Time) []model.NodeTest {
	rows := make([]model.NodeTest, 0, len(tests.active)+tests.count)
	for _, active := range tests.active {
		test := active.NodeTest
		test.RecentMbps = recentDownloadRate(active.points, now)
		rows = append(rows, test)
	}
	slices.SortFunc(rows, func(a, b model.NodeTest) int {
		return a.StartedAt.Compare(b.StartedAt)
	})
	for offset := range tests.count {
		index := (tests.next - 1 - offset + len(tests.recent)) % len(tests.recent)
		rows = append(rows, tests.recent[index])
	}
	return rows
}

func recentDownloadRate(points []downloadPoint, now time.Time) *float64 {
	if len(points) < 2 {
		return nil
	}
	cutoff := now.Add(-time.Second)
	last := points[len(points)-1]
	start := points[0].at
	previousBytes := float64(points[0].bytes)
	for i := 1; start.Before(cutoff) && i < len(points); i++ {
		next := points[i]
		if next.at.After(cutoff) {
			fraction := float64(cutoff.Sub(start)) / float64(next.at.Sub(start))
			previousBytes += (float64(next.bytes) - previousBytes) * fraction
			start = cutoff
			break
		}
		start, previousBytes = next.at, float64(next.bytes)
	}
	if start.Before(cutoff) {
		start = cutoff
	}
	rate := (float64(last.bytes) - previousBytes) * 8 / now.Sub(start).Seconds() / 1_000_000
	return &rate
}

func (p stagePipeline) measureSamples(ctx context.Context, stage string, result model.ProbeResult, count int, minimum float64, prober TCPProbe, fallback model.FailureReason) model.ProbeStats {
	id := p.progress.startNodeTest(model.NodeTest{
		Stage: stage, Candidate: result.Candidate, SampleTarget: count, MinSuccess: minimum, Connection: result.TCP,
	})
	observed, attempt := p.progress.observeSamples(ctx, stage, id)
	stats := prober.Probe(observed, result.Candidate, count, attempt)
	passed := stats.SuccessRate >= minimum
	p.progress.finishNodeTest(id, model.NodeTest{Stats: stats, Failures: nodeFailure(passed, stats.Failures, fallback)}, passed, ctx.Err() != nil)
	return stats
}

func (p stagePipeline) bandwidthNodeTest(stage string, candidate model.Candidate) model.NodeTest {
	return model.NodeTest{Stage: stage, Candidate: candidate, MinMbps: p.settings.MinBandwidthMbps, MaxBytes: p.settings.MaxDownloadBytes}
}

func bandwidthTestFailures(stats model.BandwidthStats) map[model.FailureReason]int {
	if stats.Failure == "" {
		return nil
	}
	return map[model.FailureReason]int{stats.Failure: 1}
}

func (p *h3Pipeline) endpointNodeTest(stage string, candidate model.Candidate, prior model.EndpointResult, attempts int) model.NodeTest {
	switch stage {
	case StageBandwidth:
		test := p.bandwidthNodeTest(stage, candidate)
		test.Connection, test.Request = prior.QUIC, prior.HTTP3
		return test
	case StageHTTP3:
		return model.NodeTest{Stage: stage, Candidate: candidate, Connection: prior.QUIC, SampleTarget: attempts, MinSuccess: p.settings.HTTPMinSuccessRate}
	default:
		return model.NodeTest{Stage: stage, Candidate: candidate, SampleTarget: attempts, MinSuccess: p.settings.ConnectionMinSuccessRate}
	}
}

func (p *h3Pipeline) finishEndpointTest(id uint64, test model.NodeTest, result model.EndpointResult, interrupted bool) uint64 {
	if test.Stage == StageBandwidth {
		test.Bandwidth = result.Bandwidth
		test.Failures = bandwidthTestFailures(result.Bandwidth)
		return p.progress.finishNodeTest(id, test, bandwidthPassed(model.ProbeResult{Bandwidth: test.Bandwidth}), interrupted)
	}
	stats, fallback := result.QUIC, model.FailureQUIC
	if test.Stage == StageHTTP3 {
		stats, fallback = result.HTTP3, model.FailureProtocol
	}
	passed := stats.SuccessRate >= test.MinSuccess
	test.Stats, test.Failures = stats, nodeFailure(passed, stats.Failures, fallback)
	return p.progress.finishNodeTest(id, test, passed, interrupted)
}
