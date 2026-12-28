package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// gamePage represents the data needed to render the game detail page.
type gamePage struct {
	Overview            database.GameOverview
	UpdatedAt           time.Time // the last update of the game from IGDB, in the time zone of the user
	Facts               []gameFact
	ReleaseGroups       []releaseGroup // the release dates per platform in the fact list, see releaseGroups
	CopyPlatformOptions []dbgen.Platform
	Statuses            []database.GameStatus
	OutcomeOptions      []outcomeOption
	CanAddToLibrary     bool             // the game is a standalone game outside the library: not added yet, or on the wishlist
	CanAddToWishlist    bool             // the game is a standalone game outside the library and wishlist
	CanAddDLC           bool             // the game is a DLC outside the library, and its base game is in the library
	GameLists           []dbgen.GameList // the lists of the user that hold the game, by name
	GameListOptions     []dbgen.GameList // the other lists of the user, for the add form, by name
}

// handleGame renders the game page of any game: from the library, the wishlist, or only the catalog. It shows the
// cached game; the scheduled refresh keeps it current. See loadGame for a game that isn't in the catalog. It reads path
// value igdbID. It answers 404 if IGDB doesn't know the game, and 500 if IGDB fails.
func (server *Server) handleGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := currentUser(r).ID

	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	overview, err := server.loadGame(ctx, userID, igdbID)
	if err != nil {
		server.renderFailure(w, r, "load game", err)
		return
	}

	lists, otherLists, err := server.store.ListGameListsForGame(ctx, userID, overview.Game.ID)
	if err != nil {
		server.renderFailure(w, r, "list lists of game", err)
		return
	}

	server.renderComponent(w, r,
		http.StatusOK,
		gameView(newGamePage(overview, lists, otherLists, userLocation(currentUser(r)))),
	)
}

// handleRefreshGame fetches a game from IGDB and caches it with its platforms, and for a base game also its DLC list.
// It reads path value igdbID, and redirects to the game page. It answers 404 if IGDB doesn't know the game.
func (server *Server) handleRefreshGame(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	game, err := server.fetchGame(r.Context(), igdbID)
	if err != nil {
		server.renderFailure(w, r, "refresh game", err)
		return
	}

	if !game.GameType.DLC() {
		err = server.fetchDLCs(r.Context(), igdbID)
		if err != nil {
			server.renderFailure(w, r, "refresh DLCs", err)
			return
		}
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
}

// loadGame returns the overview of the game with igdbID for the user. A game that isn't in the catalog is fetched from
// IGDB first. On the first view of a base game, loadGame also fetches its DLC. If that fails, it logs the error and
// returns the overview without DLC. Returns an error that wraps igdb.ErrGameNotFound if IGDB doesn't know the game, or
// another error if IGDB or the store fails.
func (server *Server) loadGame(ctx context.Context, userID, igdbID int64) (database.GameOverview, error) {
	overview, err := server.store.GetGame(ctx, userID, igdbID)
	if errors.Is(err, database.ErrGameNotInCatalog) {
		_, err = server.fetchGame(ctx, igdbID)
		if err != nil {
			return database.GameOverview{}, fmt.Errorf("fetch game: %w", err)
		}
		overview, err = server.store.GetGame(ctx, userID, igdbID)
	}
	if err != nil {
		return database.GameOverview{}, fmt.Errorf("get game: %w", err)
	}

	if overview.IsDLC() || overview.Game.DlcsFetchedAt != nil {
		return overview, nil
	}

	err = server.fetchDLCs(ctx, igdbID)
	if err != nil {
		server.logger.Warn("failed to fetch DLCs", "igdb_id", igdbID, "error", err)
		return overview, nil
	}

	overview, err = server.store.GetGame(ctx, userID, igdbID)
	if err != nil {
		return database.GameOverview{}, fmt.Errorf("get game: %w", err)
	}

	return overview, nil
}

// newGamePage returns the data of the game page. lists are the lists of the user that hold the game, and otherLists are
// the other lists. loc is the time zone of the user.
func newGamePage(overview database.GameOverview, lists, otherLists []dbgen.GameList, loc *time.Location) gamePage {
	var copyPlatformOptions []dbgen.Platform
	for _, platform := range overview.Platforms {
		if !slices.ContainsFunc(overview.OwnedPlatforms, func(p dbgen.Platform) bool {
			return p.IgdbID == platform.IgdbID
		}) {
			copyPlatformOptions = append(copyPlatformOptions, platform)
		}
	}

	return gamePage{
		Overview:            overview,
		UpdatedAt:           overview.Game.FetchedAt.In(loc),
		Facts:               gameFacts(overview),
		ReleaseGroups:       releaseGroups(overview.Releases),
		CopyPlatformOptions: copyPlatformOptions,
		Statuses:            database.GameStatuses,
		OutcomeOptions:      outcomeOptions(),
		CanAddToLibrary:     igdb.GameType(overview.Game.GameType).Standalone() && !overview.InLibrary,
		CanAddToWishlist: igdb.GameType(overview.Game.GameType).Standalone() &&
			!overview.InLibrary &&
			!overview.Wishlisted,
		CanAddDLC: !overview.InLibrary &&
			!overview.Wishlisted &&
			overview.IsDLC() &&
			overview.Parent != nil &&
			overview.ParentInLibrary,
		GameLists:       lists,
		GameListOptions: otherLists,
	}
}

// gameURL returns the path of the game page for the game with the given IGDB ID.
func gameURL(igdbID int64) string {
	return fmt.Sprintf("/games/%d", igdbID)
}
