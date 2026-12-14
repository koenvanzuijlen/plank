package server

import (
	"errors"
	"net/http"
	"slices"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// libraryPage represents the data needed to render the library page: the filtered and sorted entries, whether the
// library has no games before the filters, the active statuses with a toggle link for each status, all genres in the
// catalog with the selected genre IGDB ID (0 for all genres), the current and available sorts, the order with the link
// that reverses it, select mode with the link that switches it, the mass edit URL, the statuses that a mass edit offers
// and the lists that a mass edit can add the games to.
type libraryPage struct {
	Games           []database.LibraryEntry
	LibraryEmpty    bool
	Statuses        []database.GameStatus
	StatusToggles   []libraryStatusToggle
	Genres          []dbgen.Genre
	Genre           int64
	Sort            librarySort
	SortOptions     []librarySortOption
	Order           sortOrder
	OrderToggleURL  string
	Selecting       bool
	SelectToggleURL string
	EditURL         string
	EditStatuses    []database.GameStatus
	GameLists       []dbgen.GameList
}

// handleLibrary renders the library page. It reads query values status, genre, sort and order (see parseLibraryQuery),
// and returns 400 for an unknown value or an unknown genre. In select mode, it also loads the lists of the user for the
// mass edit.
func (server *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query, ok := parseLibraryQuery(r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	genres, err := server.store.ListGenres(ctx)
	if err != nil {
		server.logger.Error("failed to list genres", "error", err)
		server.renderServerError(w, r)
		return
	}
	if !knownGenre(genres, query.Genre) {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	games, err := server.store.ListLibrary(ctx, currentUser(r).ID)
	if err != nil {
		server.logger.Error("failed to list library", "error", err)
		server.renderServerError(w, r)
		return
	}
	libraryEmpty := len(games) == 0

	games = filterLibrary(games, query.Statuses)

	if query.Genre != 0 {
		gameIDs, err := server.store.GameIDsWithGenre(ctx, query.Genre)
		if err != nil {
			server.logger.Error("failed to list games by genre", "error", err)
			server.renderServerError(w, r)
			return
		}
		games = filterByGenre(games, func(e database.LibraryEntry) int64 {
			return e.Game.ID
		}, gameIDs)
	}

	games = sortLibrary(games, query.Sort, query.Order)

	var gameLists []dbgen.GameList
	if query.Selecting {
		gameLists, err = server.store.ListGameListsWithoutGames(ctx, currentUser(r).ID)
		if err != nil {
			server.logger.Error("failed to list lists", "error", err)
			server.renderServerError(w, r)
			return
		}
	}

	server.renderComponent(w, r, http.StatusOK, libraryView(libraryPage{
		Games:           games,
		LibraryEmpty:    libraryEmpty,
		Statuses:        query.Statuses,
		StatusToggles:   query.StatusToggles(),
		Genres:          genres,
		Genre:           query.Genre,
		Sort:            query.Sort,
		SortOptions:     librarySortOptions(),
		Order:           query.Order,
		OrderToggleURL:  query.OrderToggleURL(),
		Selecting:       query.Selecting,
		SelectToggleURL: query.SelectToggleURL(),
		EditURL:         query.EditURL(),
		EditStatuses:    database.GameStatuses,
		GameLists:       gameLists,
	}))
}

// handleEditLibrary changes several library games at once, see database.Store.EditLibraryGames. It reads query values
// status, sort and order (the library page to return to, see parseLibraryQuery), and form values igdb_id
// (repeatable, at least one), status (optional) and list_id (optional). At least one of status and list_id is
// needed. It redirects to the library page with the same filter and sort, outside select mode. Games that are not in
// the library are skipped, and a game that is already in the list keeps its first date, so a repeat gives the same
// result.
func (server *Server) handleEditLibrary(w http.ResponseWriter, r *http.Request) {
	query, ok := parseLibraryQuery(r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	igdbIDs, ok := formPositiveInts(r, "igdb_id")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
		return
	}
	if len(igdbIDs) == 0 {
		server.renderError(w, r, http.StatusBadRequest, "Select at least one game")
		return
	}

	var edit database.LibraryEdit

	status := database.GameStatus(r.PostFormValue("status"))
	if status != "" {
		if !status.Valid() {
			server.renderError(w, r, http.StatusBadRequest, "Invalid game status")
			return
		}
		edit.Status = &status
	}

	listID, ok := formOptionalPositiveInt(r, "list_id")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list")
		return
	}
	edit.GameListID = listID

	if edit.Status == nil && edit.GameListID == nil {
		server.renderError(w, r, http.StatusBadRequest, "Choose a new status or a list")
		return
	}

	err := server.store.EditLibraryGames(
		r.Context(),
		currentUser(r).ID,
		igdbIDs,
		edit,
		server.now().UTC(),
	)
	if err != nil {
		if errors.Is(err, database.ErrInvalidGameStatus) {
			server.renderError(w, r, http.StatusBadRequest, "Invalid game status")
			return
		}
		if errors.Is(err, database.ErrGameListNotFound) {
			server.renderError(w, r, http.StatusNotFound, "List not found")
			return
		}
		server.logger.Error("failed to edit library games", "error", err)
		server.renderServerError(w, r)
		return
	}

	query.Selecting = false
	http.Redirect(w, r, query.URL(), http.StatusSeeOther)
}

// handleAddToLibrary adds a game or a DLC to the library. It reads path value igdbID, form value next (optional)
// and, for a game, form value platform_id (optional; without it the game is added as not owned). A DLC is added
// separately from its base game, see database.Store.AddDLCToLibrary; it takes no platform_id. Other game types, such
// as bundles, get 400. It redirects to next if next is a local path (see nextPath), and to the game's page without
// next. A copy that is already owned counts as success.
func (server *Server) handleAddToLibrary(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := pathID(r, "igdbID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
		return
	}

	platformIGDBID, ok := formOptionalPositiveInt(r, "platform_id")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
		return
	}

	game, err := server.igdbClient.GameByID(r.Context(), int(igdbID))
	if err != nil {
		if errors.Is(err, igdb.ErrGameNotFound) {
			server.renderError(w, r, http.StatusNotFound, "Game not found")
		} else {
			server.logger.Error("failed to fetch game", "error", err)
			server.renderServerError(w, r)
		}
		return
	}

	isStandalone := game.GameType.Standalone()
	isDLC := game.GameType.DLC()
	if !isStandalone && !isDLC {
		server.renderError(w, r, http.StatusBadRequest, "This game type can't be added to the library")
		return
	}

	now := server.now().UTC()
	if isStandalone {
		var platform *dbgen.UpsertPlatformParams
		if platformIGDBID != nil {
			i := slices.IndexFunc(game.Platforms, func(p igdb.NamedItem) bool { return int64(p.ID) == *platformIGDBID })
			if i == -1 {
				server.renderError(w, r, http.StatusBadRequest, "Game not available for this platform")
				return
			}
			platform = new(namedItemParam[dbgen.UpsertPlatformParams](game.Platforms[i], now))
		}

		err = server.store.AddToLibrary(
			r.Context(),
			catalogGameFromIGDB(game, now),
			platform,
			currentUser(r).ID,
			now,
		)
		if err != nil && !errors.Is(err, database.ErrAlreadyOwnedOnPlatform) {
			server.logger.Error("failed to add to library", "error", err)
			server.renderServerError(w, r)
			return
		}
	} else {
		if game.ParentGameID == 0 {
			server.renderError(w, r, http.StatusBadRequest, "DLC has no base game")
			return
		}
		if platformIGDBID != nil {
			server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
			return
		}

		err := server.store.AddDLCToLibrary(r.Context(), currentUser(r).ID, int64(game.ParentGameID), int64(game.ID), now)
		if err != nil {
			if errors.Is(err, database.ErrUserGameNotFound) {
				server.renderError(w, r, http.StatusNotFound, "Base game not in library")
			} else if errors.Is(err, database.ErrDLCNotFound) {
				server.renderError(w, r, http.StatusNotFound, "DLC not found")
			} else {
				server.logger.Error("failed to add DLC to library", "error", err)
				server.renderServerError(w, r)
			}
			return
		}
	}
	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)), http.StatusSeeOther)
}

// handleRemoveFromWishlist removes a game from the wishlist. It reads path value igdbID and redirects to the home page.
// A game that isn't on the wishlist counts as success and is left as it is.
func (server *Server) handleRemoveFromWishlist(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := pathID(r, "igdbID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
		return
	}

	err := server.store.RemoveUserGame(r.Context(), currentUser(r).ID, igdbID, true)
	if err != nil && !errors.Is(err, database.ErrUserGameNotFound) {
		server.logger.Error("failed to remove from wishlist", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleRemoveFromLibrary removes a game from the library, see database.Store.RemoveUserGame for what goes with it. It
// reads path value igdbID and redirects to the home page. A game that isn't in the library counts as success and is
// left as it is.
func (server *Server) handleRemoveFromLibrary(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := pathID(r, "igdbID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
		return
	}

	err := server.store.RemoveUserGame(r.Context(), currentUser(r).ID, igdbID, false)
	if err != nil && !errors.Is(err, database.ErrUserGameNotFound) {
		server.logger.Error("failed to remove from library", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}
