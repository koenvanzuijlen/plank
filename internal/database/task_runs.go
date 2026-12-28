package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// ErrInvalidTaskRunStatus is returned when a run is finished with a status other than succeeded or failed.
var ErrInvalidTaskRunStatus = errors.New("invalid task run status")

// ErrTaskRunNotFound is returned when a task run is finished that was never started.
var ErrTaskRunNotFound = errors.New("task run not found")

// TaskRunStatus is the result of a task run, stored as text in task_runs.status.
type TaskRunStatus string

const (
	// TaskRunStatusRunning means that the task runs now.
	TaskRunStatusRunning TaskRunStatus = "running"
	// TaskRunStatusSucceeded means that the run ended without an error.
	TaskRunStatusSucceeded TaskRunStatus = "succeeded"
	// TaskRunStatusFailed means that the run ended with an error; the log has it.
	TaskRunStatusFailed TaskRunStatus = "failed"
	// TaskRunStatusInterrupted means that Plank stopped before the run ended.
	TaskRunStatusInterrupted TaskRunStatus = "interrupted"
)

// StartTaskRun stores the start of a run of task: status running, startedAt, and no end. It replaces the last run of
// task.
func (s *Store) StartTaskRun(ctx context.Context, task string, startedAt time.Time) error {
	err := s.queries.UpsertTaskRun(ctx, dbgen.UpsertTaskRunParams{
		Task:      task,
		Status:    string(TaskRunStatusRunning),
		StartedAt: startedAt,
	})
	if err != nil {
		return fmt.Errorf("upsert task run: %w", err)
	}
	return nil
}

// FinishTaskRun stores the end of the last run of task with status and finishedAt. Returns ErrInvalidTaskRunStatus if
// status is not succeeded or failed, or ErrTaskRunNotFound if task has no run.
func (s *Store) FinishTaskRun(ctx context.Context, task string, status TaskRunStatus, finishedAt time.Time) error {
	if status != TaskRunStatusSucceeded && status != TaskRunStatusFailed {
		return ErrInvalidTaskRunStatus
	}

	rows, err := s.queries.FinishTaskRun(ctx, dbgen.FinishTaskRunParams{
		Task:       task,
		Status:     string(status),
		FinishedAt: &finishedAt,
	})
	if err != nil {
		return fmt.Errorf("finish task run: %w", err)
	}
	if rows == 0 {
		return ErrTaskRunNotFound
	}
	return nil
}

// InterruptTaskRuns marks every run that is still running as interrupted. Call it at startup, before any task runs: a
// run that was running when Plank stopped never stores its end.
func (s *Store) InterruptTaskRuns(ctx context.Context) error {
	err := s.queries.InterruptTaskRuns(ctx, dbgen.InterruptTaskRunsParams{
		InterruptedStatus: string(TaskRunStatusInterrupted),
		RunningStatus:     string(TaskRunStatusRunning),
	})
	if err != nil {
		return fmt.Errorf("interrupt task runs: %w", err)
	}
	return nil
}

// ListTaskRuns returns the last run of each task that ran at least once, by task name.
func (s *Store) ListTaskRuns(ctx context.Context) (map[string]dbgen.TaskRun, error) {
	rows, err := s.queries.ListTaskRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("list task runs: %w", err)
	}
	result := make(map[string]dbgen.TaskRun, len(rows))
	for _, row := range rows {
		result[row.Task] = row
	}
	return result, nil
}
