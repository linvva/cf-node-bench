package run

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/linvva/cf-node-bench/internal/model"
)

func TestNodeTestSnapshotsRetainActiveAndBoundedRecentMeasurements(t *testing.T) {
	progress := newProgress("dashboard", time.Now(), nil)
	first := model.Candidate{IP: "192.0.2.1", Port: 443}
	second := model.Candidate{Host: "example.test", AddressType: model.AddressDomain, Port: 443}
	id := progress.startNodeTest(model.NodeTest{Stage: StageBandwidth, Candidate: first, Nodes: []model.NodeTestTarget{{Candidate: first, EndpointCount: 1}}})
	snapshot := progress.nodeTests.snapshot(time.Now())
	if !progress.linkNodeTest(id, []model.NodeTestTarget{{Candidate: second, EndpointCount: 1}}) || len(snapshot[0].Nodes) != 1 {
		t.Fatalf("attaching an alias changed a published snapshot: %+v", snapshot)
	}
	for range recentNodeTestLimit + 3 {
		progress.finishNodeTest(0, model.NodeTest{Stage: "dns"}, true, false)
	}
	updated := progress.nodeTests.snapshot(time.Now())
	if len(updated) != recentNodeTestLimit+1 || updated[0].ID != id || len(updated[0].Nodes) != 2 {
		t.Fatalf("active entries must outlive retention of completed entries: count=%d head=%+v", len(updated), updated[0])
	}
	if updated[len(updated)-1].ID != 5 {
		t.Fatalf("the oldest completed entries were not evicted: %+v", updated[len(updated)-1])
	}

	summary := model.RunSummary{NodeTests: updated}
	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded model.RunSummary
	if err := json.Unmarshal(encoded, &reloaded); err != nil || len(reloaded.NodeTests) != 0 {
		t.Fatalf("session measurements should expire on reload: count=%d err=%v", len(reloaded.NodeTests), err)
	}
}

func TestRecentDownloadRateFallsToZeroWhenTheTransferStalls(t *testing.T) {
	start := time.Now()
	points := []downloadPoint{
		{start, 0},
		{start.Add(500 * time.Millisecond), 1_000_000},
		{start.Add(time.Second), 2_000_000},
	}
	for _, tc := range []struct {
		after time.Duration
		mbps  float64
	}{
		{time.Second, 16},
		{1250 * time.Millisecond, 12},
		{1500 * time.Millisecond, 8},
		{2 * time.Second, 0},
	} {
		if rate := recentDownloadRate(points, start.Add(tc.after)); rate == nil || *rate != tc.mbps {
			t.Fatalf("at %s: got %v, want %.1f Mbps", tc.after, rate, tc.mbps)
		}
	}
}
