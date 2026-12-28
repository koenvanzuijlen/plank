package database

import (
	"testing"
	"time"
)

// taskRunT0 and taskRunT1 are the start and end times of the task runs in the tests, 72 seconds apart.
var (
	taskRunT0 = time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	taskRunT1 = taskRunT0.Add(72 * time.Second)
)

// TestInterruptTaskRuns checks that InterruptTaskRuns marks only running runs as interrupted, and leaves their end
// empty.
func TestInterruptTaskRuns(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()

	if err := store.StartTaskRun(ctx, "a", taskRunT0); err != nil {
		t.Fatalf("StartTaskRun(a) failed: %v", err)
	}
	if err := store.StartTaskRun(ctx, "b", taskRunT0); err != nil {
		t.Fatalf("StartTaskRun(b) failed: %v", err)
	}
	if err := store.FinishTaskRun(ctx, "b", TaskRunStatusSucceeded, taskRunT1); err != nil {
		t.Fatalf("FinishTaskRun(b) failed: %v", err)
	}

	if err := store.InterruptTaskRuns(ctx); err != nil {
		t.Fatalf("InterruptTaskRuns() failed: %v", err)
	}

	runs, err := store.ListTaskRuns(ctx)
	if err != nil {
		t.Fatalf("ListTaskRuns() failed: %v", err)
	}
	if got := runs["a"].Status; got != "interrupted" {
		t.Errorf("runs[a].Status = %q, want %q", got, "interrupted")
	}
	if got := runs["a"].FinishedAt; got != nil {
		t.Errorf("runs[a].FinishedAt = %v, want nil", *got)
	}
	if got := runs["b"].Status; got != "succeeded" {
		t.Errorf("runs[b].Status = %q, want %q", got, "succeeded")
	}
}

// TestTaskRunLifecycle checks what ListTaskRuns returns after each start and finish of one task. A new start replaces
// the last run and clears its end.
func TestTaskRunLifecycle(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	const task = "refresh-game-data"

	steps := []struct {
		name           string
		call           func() error
		wantStatus     string
		wantStartedAt  time.Time
		wantFinishedAt *time.Time
	}{
		{
			name:          "start",
			call:          func() error { return store.StartTaskRun(ctx, task, taskRunT0) },
			wantStatus:    "running",
			wantStartedAt: taskRunT0,
		},
		{
			name:           "finish",
			call:           func() error { return store.FinishTaskRun(ctx, task, TaskRunStatusSucceeded, taskRunT1) },
			wantStatus:     "succeeded",
			wantStartedAt:  taskRunT0,
			wantFinishedAt: &taskRunT1,
		},
		{
			name:          "start again",
			call:          func() error { return store.StartTaskRun(ctx, task, taskRunT1) },
			wantStatus:    "running",
			wantStartedAt: taskRunT1,
		},
		{
			name:           "finish failed",
			call:           func() error { return store.FinishTaskRun(ctx, task, TaskRunStatusFailed, taskRunT1) },
			wantStatus:     "failed",
			wantStartedAt:  taskRunT1,
			wantFinishedAt: &taskRunT1,
		},
	}

	for _, step := range steps {
		if err := step.call(); err != nil {
			t.Fatalf("%s: call failed: %v", step.name, err)
		}

		runs, err := store.ListTaskRuns(ctx)
		if err != nil {
			t.Fatalf("%s: ListTaskRuns() failed: %v", step.name, err)
		}
		run, ok := runs[task]
		if !ok {
			t.Fatalf("%s: ListTaskRuns() has no run of %q", step.name, task)
		}

		if run.Status != step.wantStatus {
			t.Errorf("%s: Status = %q, want %q", step.name, run.Status, step.wantStatus)
		}
		if !run.StartedAt.Equal(step.wantStartedAt) {
			t.Errorf("%s: StartedAt = %v, want %v", step.name, run.StartedAt, step.wantStartedAt)
		}
		if (run.FinishedAt == nil) != (step.wantFinishedAt == nil) ||
			(run.FinishedAt != nil && !run.FinishedAt.Equal(*step.wantFinishedAt)) {
			t.Errorf("%s: FinishedAt = %v, want %v",
				step.name, derefOrNil(run.FinishedAt), derefOrNil(step.wantFinishedAt))
		}
	}
}
