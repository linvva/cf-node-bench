package main

import (
	"github.com/linvva/cf-node-bench/internal/model"
	runengine "github.com/linvva/cf-node-bench/internal/run"
)

type taskbarProgressState uint32

// Values correspond to the Windows TBPFLAG states.
const (
	taskbarHidden        taskbarProgressState = 0
	taskbarIndeterminate taskbarProgressState = 1
	taskbarNormal        taskbarProgressState = 2
)

type taskbarProgress struct {
	state   taskbarProgressState
	percent uint64
}

func taskbarProgressFor(progress model.RunProgress) taskbarProgress {
	if progress.State != "running" {
		return taskbarProgress{}
	}
	for _, stage := range progress.Stages {
		if stage.Name == runengine.StageBandwidth && stage.Queue != nil && stage.Queue.Target > 0 {
			queue := stage.Queue
			return taskbarProgress{
				state:   taskbarNormal,
				percent: uint64(min(99, max(0, queue.Passed)*100/queue.Target)),
			}
		}
	}
	return taskbarProgress{state: taskbarIndeterminate}
}
