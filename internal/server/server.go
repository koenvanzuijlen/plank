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
)

// IGDBClient is the subset of the IGDB API the server uses. *igdb.Client implements it.
type IGDBClient interface {
	SearchGames(ctx context.Context, query string) ([]igdb.Game, error)
	GameByID(ctx context.Context, id int64) (igdb.Game, error)
	GamesByIDs(ctx context.Context, ids []int64) ([]igdb.Game, error)
	DLCs(ctx context.Context, parentID int64) ([]igdb.Game, error)
	DLCsOfGames(ctx context.Context, parentIDs []int64) ([]igdb.Game, error)
	NamedItems(ctx context.Context, endpoint string) ([]igdb.NamedItem, error)
}

// Config holds the settings of a Server. Version is shown in the footer of every page. SecureCookies sets the Secure
// flag on the session cookie, so the browser sends it only over HTTPS. RefreshSchedule is the cron expression of the
// refreshes from IGDB: the game data, and the genres, themes, game modes and platforms. An empty RefreshSchedule turns
// the schedule off.
type Config struct {
	Version         string
	SecureCookies   bool
	RefreshSchedule string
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
	server.tasks = []*task{
		{
			Name:        taskRefreshGameData,
			Label:       "Refresh game data",
			Description: "Updates the data of every game from IGDB, and deletes the games that nobody uses.",
			Schedule:    config.RefreshSchedule,
			Run:         server.RefreshCatalog,
			runNow:      make(chan struct{}),
		},
		{
			Name:        taskRefreshCatalogItems,
			Label:       "Refresh genres, themes, game modes and platforms",
			Description: "Updates the full lists of genres, themes, game modes and platforms from IGDB. Also runs at every start.",
			Schedule:    config.RefreshSchedule,
			RunAtStart:  true,
			Run:         server.RefreshCatalogItems,
			runNow:      make(chan struct{}),
		},
	}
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
