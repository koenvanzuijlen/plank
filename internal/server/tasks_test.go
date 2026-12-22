package server

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestRunOnSchedule checks that runOnSchedule calls the job at each time of the schedule and not before, and returns
// nil when the context ends.
func TestRunOnSchedule(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		// In the bubble of synctest, the clock starts at 2000-01-01 00:00:00 UTC.
		ctx, cancel := context.WithCancel(t.Context())
		runs := make(chan time.Time, 3)
		done := make(chan error)
		go func() {
			now := func() time.Time { return time.Now().UTC() }
			done <- runOnSchedule(ctx, "0 4 * * *", now, nil, func(context.Context) {
				runs <- time.Now().UTC()
			})
		}()

		steps := []struct {
			after    time.Duration // the total time since the start
			wantRuns int
			wantLast time.Time
		}{
			{3*time.Hour + 59*time.Minute, 0, time.Time{}},
			{4 * time.Hour, 1, time.Date(2000, 1, 1, 4, 0, 0, 0, time.UTC)},
			{4*time.Hour + time.Minute, 1, time.Date(2000, 1, 1, 4, 0, 0, 0, time.UTC)},
			{28 * time.Hour, 2, time.Date(2000, 1, 2, 4, 0, 0, 0, time.UTC)},
		}
		start := time.Now()
		var got []time.Time
		for _, step := range steps {
			time.Sleep(step.after - time.Since(start))
			synctest.Wait()
		receive:
			for {
				select {
				case run := <-runs:
					got = append(got, run)
				default:
					break receive
				}
			}

			if len(got) != step.wantRuns {
				t.Fatalf("after %v: runOnSchedule() runs = %v, want %d", step.after, got, step.wantRuns)
			}
			if step.wantRuns > 0 && !got[len(got)-1].Equal(step.wantLast) {
				t.Errorf("after %v: runOnSchedule() last run = %v, want %v", step.after, got[len(got)-1], step.wantLast)
			}
		}

		cancel()
		if err := <-done; err != nil {
			t.Errorf("runOnSchedule() = %v, want nil", err)
		}
	})
}

// TestRunOnScheduleInvalid checks that runOnSchedule returns an error for a schedule that gronx rejects, and never
// calls the job.
func TestRunOnScheduleInvalid(t *testing.T) {
	t.Parallel()
	var runs int
	err := runOnSchedule(t.Context(), "61 4 * * *", time.Now, nil, func(context.Context) { runs++ })
	if err == nil {
		t.Error("runOnSchedule() error = nil, want an error")
	}
	if runs != 0 {
		t.Errorf("runOnSchedule() runs = %d, want 0", runs)
	}
}

// TestRunOnScheduleRunNow checks that runOnSchedule with an empty schedule runs the job once for each value on runNow,
// and never on its own.
func TestRunOnScheduleRunNow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		// In the bubble of synctest, the clock starts at 2000-01-01 00:00:00 UTC.
		ctx, cancel := context.WithCancel(t.Context())
		runNow := make(chan struct{})
		var runs []time.Time
		done := make(chan error)
		go func() {
			now := func() time.Time { return time.Now().UTC() }
			done <- runOnSchedule(ctx, "", now, runNow, func(context.Context) {
				runs = append(runs, time.Now().UTC())
			})
		}()

		runNow <- struct{}{}
		synctest.Wait()
		want := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		if len(runs) != 1 || !runs[0].Equal(want) {
			t.Fatalf("after runNow: runOnSchedule() runs = %v, want [%v]", runs, want)
		}

		time.Sleep(48 * time.Hour)
		synctest.Wait()
		if len(runs) != 1 {
			t.Errorf("after 48h: runOnSchedule() runs = %v, want 1 run", runs)
		}

		cancel()
		if err := <-done; err != nil {
			t.Errorf("runOnSchedule() = %v, want nil", err)
		}
	})
}

// onlyTaskRun returns the stored run of the task with the given name. It fails the test if the task has no run.
func onlyTaskRun(t *testing.T, server *Server, name string) dbgen.TaskRun {
	t.Helper()
	runs, err := server.store.ListTaskRuns(t.Context())
	if err != nil {
		t.Fatalf("ListTaskRuns() failed: %v", err)
	}
	run, ok := runs[name]
	if !ok {
		t.Fatalf("ListTaskRuns() has no run of %q", name)
	}
	return run
}

// TestRunTask checks what runTask stores for a run that succeeds and for a run that fails.
func TestRunTask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		runErr     error
		wantStatus string
	}{
		{"success", nil, "succeeded"},
		{"failure", errors.New("down"), "failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.now = func() time.Time { return refreshTime }
			testTask := &task{Name: "test-task", Run: func(context.Context) error { return tt.runErr }}

			server.runTask(t.Context(), testTask)

			run := onlyTaskRun(t, server, "test-task")
			if run.Status != tt.wantStatus {
				t.Errorf("runTask() status = %q, want %q", run.Status, tt.wantStatus)
			}
			if !run.StartedAt.Equal(refreshTime) {
				t.Errorf("runTask() StartedAt = %v, want %v", run.StartedAt, refreshTime)
			}
			if run.FinishedAt == nil || !run.FinishedAt.Equal(refreshTime) {
				t.Errorf("runTask() FinishedAt = %v, want %v", derefOrNil(run.FinishedAt), refreshTime)
			}
		})
	}
}

// TestRunTaskCanceled checks that a run that stops because its context ended stays running in the database, so the
// next start can mark it as interrupted.
func TestRunTaskCanceled(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.now = func() time.Time { return refreshTime }
	ctx, cancel := context.WithCancel(t.Context())
	testTask := &task{Name: "test-task", Run: func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	}}

	server.runTask(ctx, testTask)

	run := onlyTaskRun(t, server, "test-task")
	if run.Status != "running" {
		t.Errorf("runTask() status = %q, want %q", run.Status, "running")
	}
	if run.FinishedAt != nil {
		t.Errorf("runTask() FinishedAt = %v, want nil", *run.FinishedAt)
	}
}

// TestRunTasksInterrupts checks that RunTasks marks the runs that were still running as interrupted before it starts
// the tasks.
func TestRunTasksInterrupts(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	if err := server.store.StartTaskRun(t.Context(), "old", refreshTime); err != nil {
		t.Fatalf("StartTaskRun() failed: %v", err)
	}
	server.tasks = nil

	server.RunTasks(t.Context())

	if got := onlyTaskRun(t, server, "old").Status; got != "interrupted" {
		t.Errorf("RunTasks() status of old run = %q, want %q", got, "interrupted")
	}
}

// TestRunTasksRunsAtStart checks that RunTasks runs a task with RunAtStart once at the start, and does not run a task
// without it.
func TestRunTasksRunsAtStart(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	runs := make(chan string, 2)
	newTask := func(name string, runAtStart bool) *task {
		return &task{
			Name:       name,
			RunAtStart: runAtStart,
			Run: func(context.Context) error {
				runs <- name
				return nil
			},
			runNow: make(chan struct{}),
		}
	}
	server.tasks = []*task{newTask("at-start", true), newTask("on-request", false)}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		server.RunTasks(ctx)
		close(done)
	}()

	select {
	case got := <-runs:
		if got != "at-start" {
			t.Errorf("RunTasks() ran %q, want %q", got, "at-start")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunTasks() did not run the task with RunAtStart within 5 seconds")
	}
	cancel()
	<-done

	if len(runs) != 0 {
		t.Errorf("RunTasks() ran %d more tasks, want 0", len(runs))
	}
}

// TestStartTask checks what startTask reports for an unknown task, for a task without a loop, and for a task whose loop
// waits.
func TestStartTask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		task        string
		loopWaits   bool
		wantFound   bool
		wantStarted bool
	}{
		{"unknown task", "unknown", false, false, false},
		{"no loop", taskRefreshGameData, false, true, false},
		{"loop waits", taskRefreshGameData, true, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if !tt.loopWaits {
				found, started := server.startTask(tt.task)
				if found != tt.wantFound || started != tt.wantStarted {
					t.Errorf("startTask(%q) = %v, %v, want %v, %v",
						tt.task, found, started, tt.wantFound, tt.wantStarted)
				}
				return
			}

			synctest.Test(t, func(t *testing.T) {
				testTask := &task{Name: taskRefreshGameData, runNow: make(chan struct{})}
				server.tasks = []*task{testTask}
				go func() { <-testTask.runNow }()
				synctest.Wait()

				found, started := server.startTask(tt.task)
				if found != tt.wantFound || started != tt.wantStarted {
					t.Errorf("startTask(%q) = %v, %v, want %v, %v",
						tt.task, found, started, tt.wantFound, tt.wantStarted)
				}
			})
		})
	}
}
