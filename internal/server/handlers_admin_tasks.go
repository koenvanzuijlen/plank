package server

import (
	"net/http"
	"net/url"
	"time"

	"github.com/adhocore/gronx"
	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// adminTasksPage is the data for adminTasksView. Message is the notice after "Run now", or empty.
type adminTasksPage struct {
	Tasks   []adminTaskRow
	Message string
}

// adminTaskRow is one task on the tasks page. NextRun is nil when the task has no schedule, and LastRun is nil when
// the task never ran. The times are in the time zone of the admin.
type adminTaskRow struct {
	Name        string
	Label       string
	Description string
	Schedule    string
	NextRun     *time.Time
	LastRun     *dbgen.TaskRun
}

// Running reports whether the last run of the task is still running.
func (row adminTaskRow) Running() bool {
	return row.LastRun != nil && row.LastRun.Status == string(database.TaskRunStatusRunning)
}

// adminTaskRows returns the rows of the tasks page, in the order of tasks. It computes the next run from now, whose
// location is the time zone of the schedule, and shows the times in loc.
func adminTaskRows(tasks []*task, runs map[string]dbgen.TaskRun, now time.Time, loc *time.Location) []adminTaskRow {
	rows := make([]adminTaskRow, 0, len(tasks))
	for _, t := range tasks {
		row := adminTaskRow{
			Name:        t.Name,
			Label:       t.Label,
			Description: t.Description,
			Schedule:    t.Schedule,
		}
		if t.Schedule != "" {
			next, err := gronx.NextTickAfter(t.Schedule, now, false)
			if err == nil {
				next = next.In(loc)
				row.NextRun = &next
			}
		}
		run, ok := runs[t.Name]
		if ok {
			run.StartedAt = run.StartedAt.In(loc)
			if run.FinishedAt != nil {
				finishedAt := run.FinishedAt.In(loc)
				run.FinishedAt = &finishedAt
			}
			row.LastRun = &run
		}
		rows = append(rows, row)
	}
	return rows
}

// adminTasksMessage returns the notice of the tasks page from the query values started and running, which hold a task
// name. A name that is not a task gives no notice, so the URL never puts its own text on the page.
func adminTasksMessage(tasks []*task, query url.Values) string {
	name := query.Get("started")
	t := taskByName(tasks, name)
	if t != nil {
		return t.Label + " started. Reload the page to see the result."
	}
	name = query.Get("running")
	t = taskByName(tasks, name)
	if t != nil {
		return t.Label + " is already running."
	}
	return ""
}

// taskRunStatusLabel returns the UI text of a task run status.
func taskRunStatusLabel(status string) string {
	switch status {
	case string(database.TaskRunStatusRunning):
		return "Running"
	case string(database.TaskRunStatusSucceeded):
		return "Succeeded"
	case string(database.TaskRunStatusFailed):
		return "Failed (see server log)"
	case string(database.TaskRunStatusInterrupted):
		return "Interrupted (Plank stopped)"
	}
	return status
}

// taskRunDuration returns how long run took, rounded to seconds, such as "1m12s", or an empty string if it didn't end.
func taskRunDuration(run dbgen.TaskRun) string {
	if run.FinishedAt == nil {
		return ""
	}
	return run.FinishedAt.Sub(run.StartedAt).Round(time.Second).String()
}

// handleAdminTasks renders the admin page with the background tasks: the schedule, the next run, the last run and the
// button "Run now" of each task. It reads query values started and running.
func (server *Server) handleAdminTasks(w http.ResponseWriter, r *http.Request) {
	runs, err := server.store.ListTaskRuns(r.Context())
	if err != nil {
		server.renderFailure(w, r, "list task runs", err)
		return
	}

	page := adminTasksPage{
		Tasks:   adminTaskRows(server.tasks, runs, server.now(), userLocation(currentUser(r))),
		Message: adminTasksMessage(server.tasks, r.URL.Query()),
	}
	server.renderComponent(w, r, http.StatusOK, adminTasksView(page))
}

// handleRunTask starts a task in the background. It reads path value task, and redirects to the tasks page with
// started=<task>, or with running=<task> when the task is running already, which counts as success.
func (server *Server) handleRunTask(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("task")
	found, started := server.startTask(name)
	if !found {
		server.renderError(w, r, http.StatusNotFound, "Task not found")
		return
	}
	query := url.Values{}
	if started {
		query.Set("started", name)
	} else {
		query.Set("running", name)
	}

	http.Redirect(w, r, "/admin/tasks?"+query.Encode(), http.StatusSeeOther)
}
