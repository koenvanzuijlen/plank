package server

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/schedule"
)

// TestHandleAdminTasks checks what the tasks page shows for a running run and for a scheduled task.
func TestHandleAdminTasks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, server *Server)
		want  []string
	}{
		{
			name: "running",
			setup: func(t *testing.T, server *Server) {
				if err := server.store.StartTaskRun(t.Context(), taskRefreshGameData, refreshTime); err != nil {
					t.Fatalf("StartTaskRun() failed: %v", err)
				}
			},
			want: []string{"Running", "disabled"},
		},
		{
			name: "scheduled",
			setup: func(t *testing.T, server *Server) {
				timeZone := "Europe/Amsterdam"
				if err := server.store.SetUserTimeZone(t.Context(), testUserID, &timeZone); err != nil {
					t.Fatalf("SetUserTimeZone() failed: %v", err)
				}
				server.tasks[0].Schedule = mustParse(t, "0 16 * * *")
				server.now = func() time.Time { return refreshTime }
			},
			want: []string{
				"<code>0 16 * * *</code>",
				`datetime="2026-12-02T17:00:00+01:00"`,
				"2 December 2026, 17:00",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			tt.setup(t, server)

			w := getPage(t, server, "/admin/tasks")
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
		})
	}
}

// TestHandleRunTask checks how "Run now" answers for an unknown task and for a task whose loop doesn't run.
func TestHandleRunTask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		wantStatus   int
		wantLocation string
	}{
		{"unknown task", "/admin/tasks/unknown/run", http.StatusNotFound, ""},
		{
			"no loop",
			"/admin/tasks/refresh-game-data/run",
			http.StatusSeeOther,
			"/admin/tasks?running=refresh-game-data",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postForm(t, newTestServer(t), tt.path, "")
			if w.Code != tt.wantStatus {
				t.Fatalf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			if tt.wantLocation != "" {
				assertLocation(t, w, tt.wantLocation)
			}
		})
	}
}

// TestAdminTaskRows checks which next run and last run a row of the tasks page shows, and that the times are in the
// time zone of the admin.
func TestAdminTaskRows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("LoadLocation() failed: %v", err)
	}
	nextRun := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	started := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	finished := time.Date(2026, 12, 1, 4, 1, 12, 0, time.UTC)
	ranRun := dbgen.TaskRun{
		Task:       taskRefreshGameData,
		Status:     "succeeded",
		StartedAt:  started,
		FinishedAt: &finished,
	}

	tests := []struct {
		name           string
		schedule       schedule.Schedule
		runs           map[string]dbgen.TaskRun
		wantNextRun    *time.Time
		wantStartedAt  *time.Time
		wantFinishedAt *time.Time
	}{
		{name: "scheduled, never ran", schedule: mustParse(t, "0 4 * * *"), wantNextRun: &nextRun},
		{name: "off", schedule: schedule.Schedule{}},
		{
			name:           "ran",
			schedule:       mustParse(t, "0 4 * * *"),
			runs:           map[string]dbgen.TaskRun{taskRefreshGameData: ranRun},
			wantNextRun:    &nextRun,
			wantStartedAt:  &started,
			wantFinishedAt: &finished,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks := []*task{{Name: taskRefreshGameData, Schedule: tt.schedule}}

			rows := adminTaskRows(tasks, tt.runs, now, loc)
			if len(rows) != 1 {
				t.Fatalf("len(adminTaskRows()) = %d, want 1", len(rows))
			}
			row := rows[0]

			assertTimeIn(t, "NextRun", row.NextRun, tt.wantNextRun, loc)

			if tt.wantStartedAt == nil {
				if row.LastRun != nil {
					t.Errorf("LastRun = %+v, want nil", *row.LastRun)
				}
				return
			}
			if row.LastRun == nil {
				t.Fatal("LastRun = nil, want a run")
			}
			assertTimeIn(t, "LastRun.StartedAt", &row.LastRun.StartedAt, tt.wantStartedAt, loc)
			assertTimeIn(t, "LastRun.FinishedAt", row.LastRun.FinishedAt, tt.wantFinishedAt, loc)
			if row.Running() {
				t.Errorf("Running() = %v, want %v", true, false)
			}
		})
	}

	// The conversion must not change the run in the map, which belongs to the caller.
	runs := map[string]dbgen.TaskRun{taskRefreshGameData: ranRun}
	adminTaskRows([]*task{{Name: taskRefreshGameData}}, runs, now, loc)
	if got := runs[taskRefreshGameData].FinishedAt.Location().String(); got != "UTC" {
		t.Errorf("adminTaskRows() changed FinishedAt in the map to location %q, want %q", got, "UTC")
	}
}

// assertTimeIn reports an error if got is not the same instant as want, or if got is not in loc. A nil want means that
// got must be nil.
func assertTimeIn(t *testing.T, name string, got, want *time.Time, loc *time.Location) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s = %v, want nil", name, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s = nil, want %v", name, *want)
		return
	}
	if !got.Equal(*want) {
		t.Errorf("%s = %v, want %v", name, *got, *want)
	}
	if got.Location().String() != loc.String() {
		t.Errorf("%s location = %q, want %q", name, got.Location().String(), loc.String())
	}
}

// TestAdminTasksMessage checks which notice the query values of the tasks page give.
func TestAdminTasksMessage(t *testing.T) {
	t.Parallel()
	tasks := []*task{{Name: "refresh-game-data", Label: "Refresh game data"}}

	tests := []struct {
		query string
		want  string
	}{
		{"started=refresh-game-data", "Refresh game data started. Reload the page to see the result."},
		{"running=refresh-game-data", "Refresh game data is already running."},
		{"started=refresh-game-data&running=refresh-game-data", "Refresh game data started. Reload the page to see the result."},
		{"started=unknown", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			query, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("ParseQuery(%q) failed: %v", tt.query, err)
			}
			if got := adminTasksMessage(tasks, query); got != tt.want {
				t.Errorf("adminTasksMessage(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

// TestTaskRunDuration checks the duration of a finished run and of a run that didn't end.
func TestTaskRunDuration(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	finished := started.Add(72*time.Second + 400*time.Millisecond)

	tests := []struct {
		name string
		run  dbgen.TaskRun
		want string
	}{
		{"finished", dbgen.TaskRun{StartedAt: started, FinishedAt: &finished}, "1m12s"},
		{"running", dbgen.TaskRun{StartedAt: started}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := taskRunDuration(tt.run); got != tt.want {
				t.Errorf("taskRunDuration() = %q, want %q", got, tt.want)
			}
		})
	}
}
