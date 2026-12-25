package server

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
)

func TestErrorPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		closeDB bool
		status  int
		message string
	}{
		{"bad request", http.MethodGet, "/library?sort=bogus", "", false, http.StatusBadRequest, "Invalid filter or sort"},
		{"invalid path", http.MethodGet, "/games/abc", "", false, http.StatusNotFound, "Page not found"},
		{"not found", http.MethodPost, "/games/1942/details", "status=playing", false, http.StatusNotFound, "Game not in library"},
		{"unknown URL", http.MethodGet, "/nonexistent", "", false, http.StatusNotFound, "Page not found"},
		{"server error", http.MethodGet, "/", "", true, http.StatusInternalServerError, "Something went wrong"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.closeDB {
				_ = server.store.Close()
			}
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()

			server.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Errorf("ServeHTTP() status = %d, want %d", w.Code, tt.status)
			}
			if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("ServeHTTP() Content-Type = %q, want %q", got, "text/html; charset=utf-8")
			}
			assertBodyContains(t, w, tt.message)
		})
	}
}

func TestRenderFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		err     error
		status  int
		message string
		wantLog []string // the parts of the log line, or empty when nothing is logged
	}{
		{"known error", database.ErrUserGameNotFound, http.StatusNotFound, "Game not in library", nil},
		{
			"wrapped known error", fmt.Errorf("get library user game: %w", database.ErrUserGameNotFound),
			http.StatusNotFound, "Game not in library", nil,
		},
		{"setup done", database.ErrSetupDone, http.StatusNotFound, "Page not found", nil},
		{
			"unknown error", errors.New("disk full"), http.StatusInternalServerError, "Something went wrong",
			[]string{"failed to add game", "path=/games/1942", "disk full"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			var buf bytes.Buffer
			server.logger = slog.New(slog.NewTextHandler(&buf, nil))
			w := httptest.NewRecorder()

			server.renderFailure(w, httptest.NewRequest(http.MethodGet, "/games/1942", nil), "add game", tt.err)

			if w.Code != tt.status {
				t.Errorf("renderFailure() status = %d, want %d", w.Code, tt.status)
			}
			assertBodyContains(t, w, tt.message)
			if strings.Contains(w.Body.String(), "disk full") {
				t.Error("renderFailure() body contains the error details, want only the message")
			}
			if len(tt.wantLog) == 0 && buf.Len() > 0 {
				t.Errorf("renderFailure() log = %q, want no log", buf.String())
			}
			for _, want := range tt.wantLog {
				if !strings.Contains(buf.String(), want) {
					t.Errorf("renderFailure() log = %q, want it to contain %q", buf.String(), want)
				}
			}
		})
	}
}
