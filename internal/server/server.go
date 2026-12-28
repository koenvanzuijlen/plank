// Package server implements Plank's HTTP layer: routing, request handlers, and response rendering. It also runs the
// background tasks, such as the refresh of the game data.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
	"github.com/koenvanzuijlen/plank/internal/schedule"
)

// IGDBClient is the subset of the IGDB API the server uses. *igdb.Client implements it.
type IGDBClient interface {
	SearchGames(ctx context.Context, query string) ([]igdb.Game, error)
	GameByID(ctx context.Context, id int64) (igdb.Game, error)
	GamesByIDs(ctx context.Context, ids []int64) ([]igdb.Game, error)
	DLCs(ctx context.Context, parentIDs []int64) ([]igdb.Game, error)
	ItemLists(ctx context.Context) (igdb.ItemLists, error)
}

// Config holds the settings of a Server. Version is shown in the footer of every page. SecureCookies sets the Secure
// flag on the session cookie, so the browser sends it only over HTTPS. RefreshSchedule has the times of the
// refreshes from IGDB: the game data, and the genres, themes, game modes and platforms. The zero Schedule turns the
// schedule off.
type Config struct {
	Version         string
	SecureCookies   bool
	RefreshSchedule schedule.Schedule
}

// Server holds the dependencies shared by all HTTP handlers and routes requests to them. It implements http.Handler.
type Server struct {
	mux           *http.ServeMux
	handler       http.Handler
	logger        *slog.Logger
	store         *database.Store
	igdbClient    IGDBClient
	version       string
	secureCookies bool
	// signInThrottle counts the sign-in attempts per username.
	signInThrottle *signInThrottle
	// now returns the current time. Tests replace it with a fixed time.
	now func() time.Time
	// tasks are the background tasks, in the order of the tasks page.
	tasks []*task
}

// New creates a Server with the given logger, store, IGDB client and config. New registers the routes and the
// middleware.
func New(logger *slog.Logger, store *database.Store, igdbClient IGDBClient, config Config) *Server {
	server := &Server{
		mux:            http.NewServeMux(),
		logger:         logger,
		store:          store,
		igdbClient:     igdbClient,
		version:        config.Version,
		secureCookies:  config.SecureCookies,
		signInThrottle: newSignInThrottle(),
		now:            time.Now,
	}
	server.tasks = server.newTasks(config.RefreshSchedule)
	server.routes()

	crossOrigin := http.NewCrossOriginProtection()
	server.handler = chainMiddleware(
		server.mux,
		crossOrigin.Handler,
		server.recoverPanic,
		server.requestLogging,
		contentSecurityPolicy,
	)
	return server
}

// ServeHTTP passes the request through the middleware to the routes.
func (server *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	server.handler.ServeHTTP(w, r)
}

// routes registers every HTTP route the server handles. It is called by New and must not be called again on a Server
// that is already serving. Every route needs a signed-in user, and requireUser enforces this. The routes under /admin/
// need a signed-in admin, and requireAdmin enforces this. The public routes are the health check, the static files,
// the setup, sign-in and sign-out routes, and the 404 page.
func (server *Server) routes() {
	server.mux.Handle("GET /{$}", server.requireUser(server.handleHome))
	server.mux.HandleFunc("GET /sign-in", server.handleSignInPage)
	server.mux.HandleFunc("GET /setup", server.handleSetupPage)
	server.mux.Handle("GET /search", server.requireUser(server.handleSearch))
	server.mux.Handle("GET /library", server.requireUser(server.handleLibrary))
	server.mux.Handle("GET /wishlist", server.requireUser(server.handleWishlist))
	server.mux.Handle("GET /lists", server.requireUser(server.handleGameLists))
	server.mux.Handle("GET /lists/{listID}", server.requireUser(server.handleGameList))
	server.mux.Handle("GET /stats/{year}", server.requireUser(server.handleYearReview))
	server.mux.Handle("GET /games/{igdbID}", server.requireUser(server.handleGame))
	server.mux.Handle("GET /settings/account", server.requireUser(server.handleSettingsAccount))
	server.mux.Handle("GET /settings/preferences", server.requireUser(server.handleSettingsPreferences))
	server.mux.Handle("GET /settings/export", server.requireUser(server.handleSettingsExport))
	server.mux.Handle("GET /settings/export.json", server.requireUser(server.handleExportJSON))
	server.mux.Handle("GET /admin/users", server.requireAdmin(server.handleAdminUsers))
	server.mux.Handle("GET /admin/export", server.requireAdmin(server.handleAdminExport))
	server.mux.Handle("GET /admin/export.json", server.requireAdmin(server.handleExportAllJSON))
	server.mux.Handle("GET /admin/tasks", server.requireAdmin(server.handleAdminTasks))
	server.mux.Handle("GET /static/", server.staticHandler())
	server.mux.HandleFunc("GET /health", server.handleHealth)
	server.mux.HandleFunc("GET /", server.handleNotFound)

	server.mux.HandleFunc("POST /sign-in", server.handleSignIn)
	server.mux.HandleFunc("POST /sign-out", server.handleSignOut)
	server.mux.HandleFunc("POST /setup", server.handleSetup)
	server.mux.Handle("POST /games/{igdbID}/wishlist", server.requireUser(server.handleAddToWishlist))
	server.mux.Handle("POST /games/{igdbID}/wishlist/remove", server.requireUser(server.handleRemoveFromWishlist))
	server.mux.Handle("POST /games/{igdbID}/library", server.requireUser(server.handleAddToLibrary))
	server.mux.Handle("POST /games/{igdbID}/library/remove", server.requireUser(server.handleRemoveFromLibrary))
	server.mux.Handle("POST /library/edit", server.requireUser(server.handleEditLibrary))
	server.mux.Handle("POST /lists", server.requireUser(server.handleCreateGameList))
	server.mux.Handle("POST /lists/{listID}", server.requireUser(server.handleUpdateGameList))
	server.mux.Handle("POST /lists/{listID}/delete", server.requireUser(server.handleDeleteGameList))
	server.mux.Handle("POST /lists/{listID}/remove", server.requireUser(server.handleRemoveGamesFromGameList))
	server.mux.Handle("POST /games/{igdbID}/details", server.requireUser(server.handleUpdateGameDetails))
	server.mux.Handle("POST /games/{igdbID}/refresh", server.requireUser(server.handleRefreshGame))
	server.mux.Handle("POST /games/{igdbID}/lists", server.requireUser(server.handleAddToGameList))
	server.mux.Handle("POST /games/{igdbID}/lists/{listID}/remove", server.requireUser(server.handleRemoveFromGameList))
	server.mux.Handle("POST /games/{igdbID}/copies", server.requireUser(server.handleAddOwnedCopy))
	server.mux.Handle("POST /games/{igdbID}/copies/{platformIGDBID}/remove", server.requireUser(server.handleRemoveOwnedCopy))
	server.mux.Handle("POST /games/{igdbID}/copies/{platformIGDBID}/dlcs/{dlcIGDBID}", server.requireUser(server.handleSetDLCOwned))
	server.mux.Handle("POST /games/{igdbID}/playthroughs", server.requireUser(server.handleStartPlaythrough))
	server.mux.Handle("POST /games/{igdbID}/playthroughs/{playthroughID}", server.requireUser(server.handleUpdatePlaythrough))
	server.mux.Handle("POST /games/{igdbID}/playthroughs/{playthroughID}/outcome", server.requireUser(server.handleSetPlaythroughOutcome))
	server.mux.Handle("POST /games/{igdbID}/playthroughs/{playthroughID}/delete", server.requireUser(server.handleDeletePlaythrough))
	server.mux.Handle("POST /settings/account/username", server.requireUser(server.handleChangeUsername))
	server.mux.Handle("POST /settings/account/password", server.requireUser(server.handleChangePassword))
	server.mux.Handle("POST /settings/preferences/theme", server.requireUser(server.handleSetTheme))
	server.mux.Handle("POST /settings/preferences/time-zone", server.requireUser(server.handleSetTimeZone))
	server.mux.Handle("POST /admin/users", server.requireAdmin(server.handleCreateUser))
	server.mux.Handle("POST /admin/users/{userID}/username", server.requireAdmin(server.handleAdminRenameUser))
	server.mux.Handle("POST /admin/users/{userID}/role", server.requireAdmin(server.handleSetUserRole))
	server.mux.Handle("POST /admin/users/{userID}/password", server.requireAdmin(server.handleResetPassword))
	server.mux.Handle("POST /admin/users/{userID}/delete", server.requireAdmin(server.handleDeleteUser))
	server.mux.Handle("POST /admin/tasks/{task}/run", server.requireAdmin(server.handleRunTask))
}

// handleHealth reports process liveness. It checks no dependencies and always returns 200 while the process is able to
// serve requests.
func (server *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
