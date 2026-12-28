package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// errorAnswer is the error page for a known error: its status and its message.
type errorAnswer struct {
	Err     error
	Status  int
	Message string
}

// errorAnswers are the errors that a wrong or outdated request causes, with their error pages. Every other error is a
// failure of the application.
var errorAnswers = []errorAnswer{
	{
		Err:     igdb.ErrGameNotFound,
		Status:  http.StatusNotFound,
		Message: "Game not found",
	},
	{
		Err:     database.ErrUserGameNotFound,
		Status:  http.StatusNotFound,
		Message: "Game not in library",
	},
	{
		Err:     database.ErrGameListNotFound,
		Status:  http.StatusNotFound,
		Message: "List not found",
	},
	{
		Err:     database.ErrPlaythroughNotFound,
		Status:  http.StatusNotFound,
		Message: "Playthrough not found",
	},
	{
		Err:     database.ErrDLCNotFound,
		Status:  http.StatusNotFound,
		Message: "DLC not found",
	},
	{
		Err:     database.ErrDLCNotOnCopy,
		Status:  http.StatusNotFound,
		Message: "DLC not available for this copy",
	},
	{
		Err:     database.ErrPlatformNotFound,
		Status:  http.StatusBadRequest,
		Message: "Platform not found",
	},
	{
		Err:     database.ErrPlatformNotForGame,
		Status:  http.StatusBadRequest,
		Message: "Game not available on this platform",
	},
	{
		Err:     database.ErrInvalidGameStatus,
		Status:  http.StatusBadRequest,
		Message: "Invalid game status",
	},
	{
		Err:     database.ErrInvalidPlaythroughOutcome,
		Status:  http.StatusBadRequest,
		Message: "Invalid playthrough outcome",
	},
	{
		Err:     database.ErrInvalidPlaythroughDates,
		Status:  http.StatusBadRequest,
		Message: "Invalid playthrough dates",
	},
	{
		Err:     database.ErrSetupDone,
		Status:  http.StatusNotFound,
		Message: "Page not found",
	},
}

// renderFailure answers a request that failed with err. An error in errorAnswers renders its error page. Every other
// error is logged and renders the server error page. action completes the sentence "failed to …" in the log.
func (server *Server) renderFailure(w http.ResponseWriter, r *http.Request, action string, err error) {
	for _, answer := range errorAnswers {
		if errors.Is(err, answer.Err) {
			server.renderError(w, r, answer.Status, answer.Message)
			return
		}
	}
	server.logger.Error("failed to "+action, "path", r.URL.Path, "error", err)
	server.renderServerError(w, r)
}

// renderServerError renders the error page for a 500 with a generic message. The caller logs the details first.
func (server *Server) renderServerError(w http.ResponseWriter, r *http.Request) {
	server.renderError(w, r, http.StatusInternalServerError, "Something went wrong")
}

// handleNotFound renders the error page with a 404. It answers every GET request that no other route matches, and
// every request with an invalid value in its path. It reads no request values.
func (server *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	server.renderError(w, r, http.StatusNotFound, "Page not found")
}

// errorPage is the data for errorView: the HTTP status code and the message that the handler wrote.
type errorPage struct {
	Status  int
	Message string
}

// renderError renders the error page with status and message in the page layout. The handler writes the message, so
// it never contains internal error details.
func (server *Server) renderError(w http.ResponseWriter, r *http.Request, status int, message string) {
	server.renderComponent(w, r, status, errorView(errorPage{
		Status:  status,
		Message: message,
	}))
}

// renderComponent renders component and writes the result with the given status code. If rendering fails, it logs the
// error and responds with a plain-text 500, without writing a partial page. The fallback is plain text, so a failure
// of the error page itself cannot loop.
func (server *Server) renderComponent(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	var buf bytes.Buffer
	if err := component.Render(withVersion(r.Context(), server.version), &buf); err != nil {
		server.logger.Error("failed to render component", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// versionContextKey is the context key for the version of Plank. Its type is unexported, so no other
// package can use the same key.
type versionContextKey struct{}

// withVersion returns a copy of ctx that holds version.
func withVersion(ctx context.Context, version string) context.Context {
	return context.WithValue(ctx, versionContextKey{}, version)
}

// versionFromContext returns the version that withVersion put in ctx. It returns "" if ctx holds no version.
func versionFromContext(ctx context.Context) string {
	v, _ := ctx.Value(versionContextKey{}).(string)
	return v
}
