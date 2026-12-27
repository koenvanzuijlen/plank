package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// maxNotesLength defines the maximum allowed length for game notes.
const maxNotesLength = 10_000

// igdbPageTimeout is the longest time that a page waits for one IGDB request. It is shorter than the limit of the
// IGDB client, because the user sees no page during the wait.
const igdbPageTimeout = 3 * time.Second

// outcomeOption is a playthrough outcome as offered on the game page.
type outcomeOption struct {
	Value string
	Label string
}

// outcomeOptions returns all playthrough outcomes in display order with their labels, for the outcome buttons.
func outcomeOptions() []outcomeOption {
	options := make([]outcomeOption, 0, len(database.PlaythroughOutcomes))
	for _, outcome := range database.PlaythroughOutcomes {
		options = append(options, outcomeOption{
			Value: string(outcome),
			Label: outcomeLabel(string(outcome)),
		})
	}
	return options
}

// gameFactValue is one value of a fact on the game page. Href is the URL that the value links to, or empty for
// plain text.
type gameFactValue struct {
	Text string
	Href string
}

// gameFact is one row of the fact list on the game page: a term, such as "Genres", and its values.
type gameFact struct {
	Term   string
	Values []gameFactValue
}

// factValues returns the fact value of each item, in the order of items.
func factValues[T any](items []T, value func(T) gameFactValue) []gameFactValue {
	result := make([]gameFactValue, 0, len(items))
	for _, item := range items {
		result = append(result, value(item))
	}
	return result
}

// gameFacts returns the rows of the fact list on the game page, in display order: the genres, themes, game modes,
// developers, publishers, series and franchises. A row without values is left out. The genres link to the library
// filtered by that genre. The release dates are not a fact row; see releaseGroups.
func gameFacts(overview database.GameOverview) []gameFact {
	facts := []gameFact{}
	add := func(term string, values []gameFactValue) {
		if len(values) > 0 {
			facts = append(facts, gameFact{
				Term:   term,
				Values: values,
			})
		}
	}
	add("Genres", factValues(overview.Genres, func(g dbgen.Genre) gameFactValue {
		return gameFactValue{Text: g.Name, Href: libraryGenreURL(g.IgdbID)}
	}))
	add("Themes", factValues(overview.Themes, func(t dbgen.Theme) gameFactValue {
		return gameFactValue{Text: t.Name}
	}))
	add("Game modes", factValues(overview.GameModes, func(gm dbgen.GameMode) gameFactValue {
		return gameFactValue{Text: gm.Name}
	}))
	add("Developers", factValues(overview.Developers, func(c dbgen.Company) gameFactValue {
		return gameFactValue{Text: c.Name}
	}))
	add("Publishers", factValues(overview.Publishers, func(c dbgen.Company) gameFactValue {
		return gameFactValue{Text: c.Name}
	}))
	add("Series", factValues(overview.Series, func(s dbgen.Series) gameFactValue {
		return gameFactValue{Text: s.Name}
	}))
	add("Franchises", factValues(overview.Franchises, func(f dbgen.Franchise) gameFactValue {
		return gameFactValue{Text: f.Name}
	}))
	return facts
}

// gamePage represents the data needed to render the game detail page.
type gamePage struct {
	Overview            database.GameOverview
	IsDLC               bool      // the game is a DLC, also when its base game is not in the catalog
	UpdatedAt           time.Time // the last update of the game from IGDB, in the time zone of the user
	Facts               []gameFact
	ReleaseGroups       []releaseGroup // the release dates per platform in the fact list, see releaseGroups
	CopyPlatformOptions []dbgen.Platform
	Statuses            []database.GameStatus
	CurrentStatus       database.GameStatus
	CurrentRating       int64
	OutcomeOptions      []outcomeOption
	MaxNotesLength      int64
	CanAddToLibrary     bool             // the game is a standalone game outside the library: not added yet, or on the wishlist
	CanAddToWishlist    bool             // the game is a standalone game outside the library and wishlist
	CanAddDLC           bool             // the game is a DLC outside the library, and its base game is in the library
	GameLists           []dbgen.GameList // the lists of the user that hold the game, by name
	GameListOptions     []dbgen.GameList // the other lists of the user, for the add form, by name
}

// fetchGame fetches a game from IGDB, caches it in the catalog with its platforms, and returns it. Only the IGDB call
// is limited to igdbPageTimeout. Errors wrap the IGDB error, so callers can check for igdb.ErrGameNotFound.
func (server *Server) fetchGame(ctx context.Context, igdbID int64) (igdb.Game, error) {
	now := server.now().UTC()

	igdbCtx, cancel := context.WithTimeout(ctx, igdbPageTimeout)
	defer cancel()
	game, err := server.igdbClient.GameByID(igdbCtx, igdbID)
	if err != nil {
		return igdb.Game{}, fmt.Errorf("fetch from igdb: %w", err)
	}

	err = server.store.SaveGame(ctx, catalogGameFromIGDB(game), now)
	if err != nil {
		return igdb.Game{}, fmt.Errorf("save game: %w", err)
	}
	return game, nil
}

// handleGame renders the game page of any game: from the library, the wishlist, or only the catalog. It shows the
// cached game; the scheduled refresh keeps it current. A game that isn't in the catalog is fetched from IGDB and cached
// first: 404 if IGDB doesn't know it, 500 if IGDB fails. On the first view of a base game it fetches and caches its
// DLC; if that fails, the error is logged and the page renders without DLC. It also lists the lists of the user for the
// section "Your lists". It reads path value igdbID.
func (server *Server) handleGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := currentUser(r).ID

	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	overview, err := server.store.GetGame(ctx, userID, igdbID)
	switch {
	case err == nil:
		// Game found in the catalog, proceed.
	case errors.Is(err, database.ErrGameNotInCatalog):
		_, fetchErr := server.fetchGame(ctx, igdbID)
		if fetchErr != nil {
			server.renderFailure(w, r, "fetch game", fetchErr)
			return
		}
		overview, err = server.store.GetGame(ctx, userID, igdbID)
		if err != nil {
			server.renderFailure(w, r, "get game", err)
			return
		}
	default:
		server.renderFailure(w, r, "get game", err)
		return
	}

	if overview.Game.DlcsFetchedAt == nil && !igdb.GameType(overview.Game.GameType).DLC() {
		err := server.fetchDLCs(ctx, igdbID)
		if err != nil {
			server.logger.Warn("failed to fetch DLCs", "igdb_id", igdbID, "error", err)
		} else {
			overview, err = server.store.GetGame(ctx, userID, igdbID)
			if err != nil {
				server.renderFailure(w, r, "get game", err)
				return
			}
		}
	}

	gameLists, gameListOptions, err := server.store.ListGameListsForGame(ctx, userID, overview.Game.ID)
	if err != nil {
		server.renderFailure(w, r, "list lists of game", err)
		return
	}

	var copyPlatformOptions []dbgen.Platform
	for _, platform := range overview.Platforms {
		if !slices.ContainsFunc(overview.OwnedPlatforms, func(p dbgen.Platform) bool {
			return p.IgdbID == platform.IgdbID
		}) {
			copyPlatformOptions = append(copyPlatformOptions, platform)
		}
	}

	pageData := gamePage{
		Overview:            overview,
		IsDLC:               igdb.GameType(overview.Game.GameType).DLC(),
		UpdatedAt:           overview.Game.FetchedAt.In(userLocation(currentUser(r))),
		Facts:               gameFacts(overview),
		ReleaseGroups:       releaseGroups(overview.Releases),
		CopyPlatformOptions: copyPlatformOptions,
		Statuses:            database.GameStatuses,
		OutcomeOptions:      outcomeOptions(),
		MaxNotesLength:      maxNotesLength,
		CanAddToLibrary: igdb.GameType(overview.Game.GameType).Standalone() &&
			(overview.UserGame == nil || overview.UserGame.Wishlisted),
		CanAddToWishlist: igdb.GameType(overview.Game.GameType).Standalone() &&
			overview.UserGame == nil,
		CanAddDLC: overview.UserGame == nil &&
			igdb.GameType(overview.Game.GameType).DLC() &&
			overview.Parent != nil &&
			overview.ParentInLibrary,
		GameLists:       gameLists,
		GameListOptions: gameListOptions,
	}
	if overview.UserGame != nil {
		pageData.CurrentStatus = database.GameStatus(derefOrZero(overview.UserGame.Status))
		pageData.CurrentRating = derefOrZero(overview.UserGame.Rating)
	}

	server.renderComponent(w, r, http.StatusOK, gameView(pageData))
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

// handleUpdateGameDetails updates the status, rating and notes of a library game. It reads path value igdbID and form
// values status, rating (optional) and notes (optional), and redirects to the game page.
func (server *Server) handleUpdateGameDetails(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	status := database.GameStatus(r.PostFormValue("status"))
	if !status.Valid() {
		server.renderError(w, r, http.StatusBadRequest, "Invalid game status")
		return
	}

	rating, ok := formOptionalPositiveInt(r, "rating")
	if !ok || (rating != nil && *rating > 10) {
		server.renderError(w, r, http.StatusBadRequest, "Invalid rating")
		return
	}

	notes := strings.TrimSpace(r.PostFormValue("notes"))
	if utf8.RuneCountInString(notes) > maxNotesLength {
		server.renderError(w, r, http.StatusBadRequest, "Notes too long")
		return
	}

	err := server.store.UpdateGameDetails(r.Context(), currentUser(r).ID, igdbID, database.GameDetails{
		Status: status,
		Rating: rating,
		Notes:  ptrIfNonZero(notes),
	})
	if err != nil {
		server.renderFailure(w, r, "update game details", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
}
