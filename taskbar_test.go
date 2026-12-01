package main

import (
	"testing"

	"github.com/linvva/cf-node-bench/internal/model"
	runengine "github.com/linvva/cf-node-bench/internal/run"
)

func TestTaskbarRunProgress(t *testing.T) {
	progress := model.RunProgress{
		State:  "running",
		Stages: []model.StageProgress{{Name: runengine.StageBandwidth, Passed: 20}},
	}
	if got := taskbarProgressFor(progress); got.state != taskbarIndeterminate {
		t.Fatalf("expected activity before a new-node target is available, got %+v", got)
	}
	queue := &model.StageQueue{Passed: 3, Target: 10}
	progress.Stages[0].Queue = queue
	if got := taskbarProgressFor(progress); got != (taskbarProgress{state: taskbarNormal, percent: 30}) {
		t.Fatalf("expected percentage from the new-node queue, got %+v", got)
	}
	queue.Passed = 11
	if got := taskbarProgressFor(progress); got.percent != 99 {
		t.Fatalf("expected progress to stop short of completion while work remains, got %+v", got)
	}
	for _, state := range []string{"completed", "cancelled"} {
		progress.State = state
		if got := taskbarProgressFor(progress); got.state != taskbarHidden {
			t.Fatalf("expected hidden progress for %s, got %+v", state, got)
		}
	}
}
