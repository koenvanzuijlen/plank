package server

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/schedule"
)

// The names of the tasks. A name is the stable ID of a task in URLs and in the database.
const (
	// taskRefreshGameData is the name of the task that refreshes the game data from IGDB.
	taskRefreshGameData = "refresh-game-data"
	// taskRefreshCatalogItems is the name of the task that refreshes the genres, themes, game modes and platforms from
	// IGDB.
	taskRefreshCatalogItems = "refresh-catalog-items"
)

// task is a job that Plank runs in the background, on its schedule or on request. Name is the stable ID in URLs
// and in the database. Label and Description are the text of the tasks page. With the zero Schedule, the task runs only
// on request. RunAtStart runs the task once when RunTasks starts, before the first wait for the schedule. runNow
// receives the requests to run the task now.
type task struct {
	Name        string
	Label       string
	Description string
	Schedule    schedule.Schedule
	RunAtStart  bool
	Run         func(ctx context.Context) error
	runNow      chan struct{}
}

// newTasks returns the background tasks of Plank, in the order of the tasks page. The refreshes from IGDB run at the
// times of refresh.
func (server *Server) newTasks(refresh schedule.Schedule) []*task {
	return []*task{
		{
			Name:        taskRefreshGameData,
			Label:       "Refresh game data",
			Description: "Updates the data of every game from IGDB, and deletes the games that nobody uses.",
			Schedule:    refresh,
			Run:         server.refreshCatalog,
			runNow:      make(chan struct{}),
		},
		{
			Name:        taskRefreshCatalogItems,
			Label:       "Refresh genres, themes, game modes and platforms",
			Description: "Updates the full lists of genres, themes, game modes and platforms from IGDB. Also runs at every start.",
			Schedule:    refresh,
			RunAtStart:  true,
			Run:         server.refreshCatalogItems,
			runNow:      make(chan struct{}),
		},
	}
}

// RunTasks runs every task on its schedule and on request (startTask), until ctx ends. It first marks the runs that
// were still running when Plank stopped as interrupted. Then it runs each task with RunAtStart once. It returns
// when every task has stopped.
func (server *Server) RunTasks(ctx context.Context) {
	err := server.store.InterruptTaskRuns(ctx)
	if err != nil {
		server.logger.Error("failed to mark interrupted task runs", "error", err)
	}
	var wg sync.WaitGroup
	for _, t := range server.tasks {
		wg.Go(func() { server.runTaskLoop(ctx, t) })
	}
	wg.Wait()
}

// runTaskLoop runs t once when t.RunAtStart is true, then on its schedule and on request until ctx ends.
func (server *Server) runTaskLoop(ctx context.Context, t *task) {
	if t.Schedule.String() != "" {
		server.logger.Info("Scheduled task", "task", t.Name, "schedule", t.Schedule.String())
	} else {
		server.logger.Info("Task runs on request only", "task", t.Name)
	}
	if t.RunAtStart {
		server.runTask(ctx, t)
	}
	runOnSchedule(ctx, t.Schedule, server.now, t.runNow, func(ctx context.Context) {
		server.runTask(ctx, t)
	})
}

// runOnSchedule calls job at each time of sched, and each time runNow receives a value, until ctx ends. When sched has
// no next time, job runs only on request. It computes the next time from now, in the location of the time that now
// returns, and waits again after job returns, so two calls never overlap. It returns when ctx ends.
func runOnSchedule(
	ctx context.Context,
	sched schedule.Schedule,
	now func() time.Time,
	runNow <-chan struct{},
	job func(context.Context),
) {
	for {
		var timer *time.Timer
		var timerC <-chan time.Time

		next, ok := sched.Next(now())
		if ok {
			timer = time.NewTimer(next.Sub(now()))
			timerC = timer.C
		}

		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-timerC:
		case <-runNow:
		}

		if timer != nil {
			timer.Stop()
		}
		job(ctx)
	}
}

// runTask runs t once and stores the run: running at the start, then succeeded or failed at the end. It logs a failed
// run. A run that stops because ctx ended stays running in the database, and RunTasks marks it as interrupted at the
// next start.
func (server *Server) runTask(ctx context.Context, t *task) {
	err := server.store.StartTaskRun(ctx, t.Name, server.now().UTC())
	if err != nil {
		server.logger.Error("failed to store task start", "task", t.Name, "error", err)
	}

	err = t.Run(ctx)
	if ctx.Err() != nil {
		return
	}
	status := database.TaskRunStatusSucceeded
	if err != nil {
		status = database.TaskRunStatusFailed
		server.logger.Error("task failed", "task", t.Name, "error", err)
	}

	err = server.store.FinishTaskRun(ctx, t.Name, status, server.now().UTC())
	if err != nil {
		server.logger.Error("failed to store task end", "task", t.Name, "error", err)
	}
	server.logger.Info("Task finished", "task", t.Name, "status", status)
}

// startTask asks the task with the given name to run now, without waiting for the run. It reports found false if no
// task has that name, and started false if the task is running already or RunTasks doesn't run.
func (server *Server) startTask(name string) (found, started bool) {
	t := taskByName(server.tasks, name)
	if t == nil {
		return false, false
	}
	select {
	case t.runNow <- struct{}{}:
		return true, true
	default:
		return true, false
	}
}

// taskByName returns the task in tasks with the given name, or nil if there is none.
func taskByName(tasks []*task, name string) *task {
	i := slices.IndexFunc(tasks, func(t *task) bool { return t.Name == name })
	if i == -1 {
		return nil
	}
	return tasks[i]
}
