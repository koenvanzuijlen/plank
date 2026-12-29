package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// librarySorts are the sorts of the library page.
var librarySorts = listSort[database.LibraryEntry]{
	Game: func(e database.LibraryEntry) dbgen.Game {
		return e.Game
	},
	Fields: []sortField[database.LibraryEntry]{
		{
			Value:        "title",
			Label:        "Title",
			DefaultOrder: sortOrderAsc,
			Compare:      nil,
			Detail:       nil,
		},
		ratingSort(func(e database.LibraryEntry) int64 { return e.Rating }),
		{
			Value:        "started",
			Label:        "Date started",
			DefaultOrder: sortOrderDesc,
			Compare: func(a, b database.LibraryEntry, order sortOrder) int {
				return compareNilLast(a.LastStartedAt, b.LastStartedAt, time.Time.Compare, order)
			},
			Detail: func(e database.LibraryEntry, _ *time.Location) cardDetail {
				return dateDetail("Started", e.LastStartedAt)
			},
		}, {
			Value:        "finished",
			Label:        "Date finished",
			DefaultOrder: sortOrderDesc,
			Compare: func(a, b database.LibraryEntry, order sortOrder) int {
				return compareNilLast(a.LastFinishedAt, b.LastFinishedAt, time.Time.Compare, order)
			},
			Detail: func(e database.LibraryEntry, _ *time.Location) cardDetail {
				return dateDetail("Finished", e.LastFinishedAt)
			},
		},
		addedSort(func(e database.LibraryEntry) time.Time { return e.AddedAt }),
	},
}

// libraryPage represents the data needed to render the library page: the filtered and sorted entries, the function that
// gives the card detail of a game, whether the library has no games before the filters, the active statuses with a
// toggle link for each status, all genres in the catalog with the selected genre IGDB ID (0 for all genres), the sort
// form, select mode with the link that switches it, the mass edit URL, the statuses that a mass edit offers and the
// lists that a mass edit can add the games to.
type libraryPage struct {
	Games           []database.LibraryEntry
	CardDetail      func(database.LibraryEntry) cardDetail
	LibraryEmpty    bool
	Statuses        []database.GameStatus
	StatusToggles   []libraryStatusToggle
	Genres          []dbgen.Genre
	Genre           int64
	SortForm        sortFormData
	Selecting       bool
	SelectToggleURL string
	EditURL         string
	EditStatuses    []database.GameStatus
	GameLists       []dbgen.GameList
}

// handleLibrary renders the library page. It reads query values status, genre, q, sort, order and select (see
// parseLibraryQuery), and returns 400 for an unknown value or an unknown genre. In select mode, it also loads the lists
// of the user for the mass edit.
func (server *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query, ok := parseLibraryQuery(r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	genres, err := server.store.ListGenres(ctx)
	if err != nil {
		server.renderFailure(w, r, "list genres", err)
		return
	}
	if !knownGenre(genres, query.Genre) {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	games, err := server.store.ListLibrary(ctx, currentUser(r).ID)
	if err != nil {
		server.renderFailure(w, r, "list library", err)
		return
	}
	libraryEmpty := len(games) == 0

	games = filterLibrary(games, query.Statuses)

	if query.Genre != 0 {
		gameIDs, err := server.store.ListGameIDsWithGenre(ctx, query.Genre)
		if err != nil {
			server.renderFailure(w, r, "list games by genre", err)
			return
		}
		games = filterByGenre(games, func(e database.LibraryEntry) int64 {
			return e.Game.ID
		}, gameIDs)
	}

	games = librarySorts.Apply(games, query.listQuery)

	var gameLists []dbgen.GameList
	if query.Selecting {
		gameLists, err = server.store.ListGameListsWithoutGames(ctx, currentUser(r).ID)
		if err != nil {
			server.renderFailure(w, r, "list lists", err)
			return
		}
	}

	server.renderComponent(w, r, http.StatusOK, libraryView(libraryPage{
		Games:           games,
		CardDetail:      librarySorts.CardDetail(query.Sort, userLocation(currentUser(r))),
		LibraryEmpty:    libraryEmpty,
		Statuses:        query.Statuses,
		StatusToggles:   query.StatusToggles(),
		Genres:          genres,
		Genre:           query.Genre,
		SortForm:        librarySorts.Form("/library", query.listQuery, query.OrderToggleURL()),
		Selecting:       query.Selecting,
		SelectToggleURL: query.SelectToggleURL(),
		EditURL:         query.EditURL(),
		EditStatuses:    database.GameStatuses,
		GameLists:       gameLists,
	}))
}

// handleEditLibrary changes several library games at once, see database.Store.EditLibraryGames. It reads query values
// status, genre, q, sort and order (the library page to return to, see parseLibraryQuery), and form values igdb_id
// (repeatable, at least one), status (optional) and list_id (optional). At least one of status and list_id is
// needed. It redirects to the library page with the same filters and sort, outside select mode. Games that are not in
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
		server.renderFailure(w, r, "edit library games", err)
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
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	platformIGDBID, ok := formOptionalPositiveInt(r, "platform_id")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
		return
	}

	game, err := server.igdbClient.GameByID(r.Context(), igdbID)
	if err != nil {
		server.renderFailure(w, r, "fetch game", err)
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
		err = server.store.AddToLibrary(
			r.Context(),
			currentUser(r).ID,
			catalogGameFromIGDB(game),
			platformIGDBID,
			now,
		)
		if err != nil {
			server.renderFailure(w, r, "add to library", err)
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

		err := server.store.AddDLCToLibrary(r.Context(), currentUser(r).ID, game.ParentGameID, game.ID, now)
		if err != nil {
			if errors.Is(err, database.ErrUserGameNotFound) {
				server.renderError(w, r, http.StatusNotFound, "Base game not in library")
			} else {
				server.renderFailure(w, r, "add DLC to library", err)
			}
			return
		}
	}
	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)), http.StatusSeeOther)
}

// handleRemoveFromLibrary removes a game from the library, see database.Store.RemoveFromLibrary for what goes with it.
// It reads path value igdbID and redirects to the home page. A game that isn't in the library counts as success and is
// left as it is.
func (server *Server) handleRemoveFromLibrary(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	err := server.store.RemoveFromLibrary(r.Context(), currentUser(r).ID, igdbID)
	if err != nil {
		server.renderFailure(w, r, "remove from library", err)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// libraryQuery holds the query values of the library page: the active statuses, the genre IGDB ID (0 for all genres),
// the shared values (see listQuery), and select mode.
type libraryQuery struct {
	Statuses []database.GameStatus
	Genre    int64
	listQuery
	Selecting bool
}

// parseLibraryQuery returns the library query in values. It reads status (repeatable; empty values are skipped, none
// means all statuses), genre (the IGDB ID of a genre, or empty for all genres), q, sort and order (see listSort.Parse),
// and select (true for select mode, or empty). ok is false if a value is unknown.
func parseLibraryQuery(values url.Values) (libraryQuery, bool) {
	statuses := make([]database.GameStatus, 0, len(values["status"]))
	for _, s := range values["status"] {
		if s == "" {
			continue
		}
		status := database.GameStatus(s)
		if !status.Valid() {
			return libraryQuery{}, false
		}
		statuses = append(statuses, status)
	}

	genre, ok := parseGenreID(values.Get("genre"))
	if !ok {
		return libraryQuery{}, false
	}

	list, ok := librarySorts.Parse(values)
	if !ok {
		return libraryQuery{}, false
	}

	selecting, ok := parseSelecting(values)
	if !ok {
		return libraryQuery{}, false
	}

	return libraryQuery{
		Statuses:  statuses,
		Genre:     genre,
		listQuery: list,
		Selecting: selecting,
	}, true
}

// URL returns the library page URL for q, with select=true in select mode. See values for the order of the statuses.
func (q libraryQuery) URL() string {
	values := q.values()
	if q.Selecting {
		values.Set("select", "true")
	}
	return "/library?" + values.Encode()
}

// values returns the statuses, the genre and the shared values of q as query values. The statuses are in the order of
// database.GameStatuses, each status once. A query without a genre has no genre value.
func (q libraryQuery) values() url.Values {
	values := q.sharedValues()
	for _, status := range database.GameStatuses {
		if slices.Contains(q.Statuses, status) {
			values.Add("status", string(status))
		}
	}
	if q.Genre != 0 {
		values.Set("genre", strconv.FormatInt(q.Genre, 10))
	}
	return values
}

// OrderToggleURL returns the library page URL for q with the order reversed. q is not changed.
func (q libraryQuery) OrderToggleURL() string {
	next := q
	next.Sort.Order = q.Sort.Order.Reverse()
	return next.URL()
}

// SelectToggleURL returns the library page URL for q with select mode switched on or off. q is not changed.
func (q libraryQuery) SelectToggleURL() string {
	next := q
	next.Selecting = !q.Selecting
	return next.URL()
}

// EditURL returns the mass edit URL for q. Its query is the library page to return to after the edit, without select
// mode.
func (q libraryQuery) EditURL() string {
	return "/library/edit?" + q.values().Encode()
}

// libraryStatusToggle is a status filter link on the library page. Href is the library URL with Status switched on or
// off.
type libraryStatusToggle struct {
	Status database.GameStatus
	Active bool
	Href   string
}

// StatusToggles returns one toggle for each status in database.GameStatuses. An active toggle links to q without its
// status. An inactive toggle links to q with its status added. q is not changed.
func (q libraryQuery) StatusToggles() []libraryStatusToggle {
	toggles := make([]libraryStatusToggle, 0, len(database.GameStatuses))
	for _, status := range database.GameStatuses {
		active := slices.Contains(q.Statuses, status)

		next := q
		if active {
			next.Statuses = slices.DeleteFunc(slices.Clone(q.Statuses), func(s database.GameStatus) bool {
				return s == status
			})
		} else {
			next.Statuses = append(slices.Clone(q.Statuses), status)
		}

		toggles = append(toggles, libraryStatusToggle{
			Status: status,
			Active: active,
			Href:   next.URL(),
		})
	}
	return toggles
}

// filterLibrary returns the entries with one of the given statuses, or all entries if statuses is empty. It modifies
// entries in place.
func filterLibrary(entries []database.LibraryEntry, statuses []database.GameStatus) []database.LibraryEntry {
	if len(statuses) == 0 {
		return entries
	}
	entries = slices.DeleteFunc(entries, func(e database.LibraryEntry) bool {
		return !slices.Contains(statuses, e.Status)
	})
	return entries
}

// libraryGenreURL returns the library page URL that shows the games with the genre with the given IGDB ID, with the
// default sort and order.
func libraryGenreURL(genreIGDBID int64) string {
	query := libraryQuery{
		Genre: genreIGDBID,
		Sort:  librarySorts.Default(),
	}
	return query.URL()
}
