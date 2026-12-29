package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// The maximum lengths of the name and the description of a list, in characters.
const (
	maxGameListNameLength        = 100
	maxGameListDescriptionLength = 1_000
)

// gameListSorts are the sorts of a list page.
var gameListSorts = listSort[database.GameListEntry]{
	Game: func(e database.GameListEntry) dbgen.Game {
		return e.Game
	},
	Fields: []sortField[database.GameListEntry]{
		{
			Value:        "title",
			Label:        "Title",
			DefaultOrder: sortOrderAsc,
			Compare:      nil,
			Detail:       nil,
		},
		ratingSort(func(e database.GameListEntry) int64 { return e.Rating }),
		addedSort(func(e database.GameListEntry) time.Time { return e.AddedAt }),
		{
			Value:        "released",
			Label:        "Release date",
			DefaultOrder: sortOrderAsc,
			Compare: func(a, b database.GameListEntry, order sortOrder) int {
				return compareNilLast(a.Game.ReleasedAt, b.Game.ReleasedAt, time.Time.Compare, order)
			},
			Detail: nil,
		},
	},
}

// gameListsPage is the data for gameListsView: the lists of the user with their summaries, and the values and the
// message of a failed create.
type gameListsPage struct {
	Lists       []database.GameListSummary
	Name        string
	Description string
	Error       string
}

// handleGameLists renders the overview of the lists of the signed-in user, with the form that creates a list.
func (server *Server) handleGameLists(w http.ResponseWriter, r *http.Request) {
	server.renderGameLists(w, r, http.StatusOK, gameListsPage{})
}

// handleCreateGameList creates a list for the signed-in user. It reads form values name and description
// (optional), and redirects to the page of the new list.
func (server *Server) handleCreateGameList(w http.ResponseWriter, r *http.Request) {
	details, problem := gameListDetailsFromForm(r)

	if problem != "" {
		server.renderGameLists(w, r, http.StatusBadRequest, gameListsPage{
			Name:        details.Name,
			Description: derefOrZero(details.Description),
			Error:       problem,
		})
		return
	}

	list, err := server.store.CreateGameList(r.Context(), currentUser(r).ID, details)
	if err != nil {
		if errors.Is(err, database.ErrGameListNameTaken) {
			server.renderGameLists(w, r, http.StatusBadRequest, gameListsPage{
				Name:        details.Name,
				Description: derefOrZero(details.Description),
				Error:       "You already have a list with this name",
			})
			return
		}
		server.renderFailure(w, r, "create list", err)
		return
	}

	http.Redirect(w, r, gameListURL(list.ID), http.StatusSeeOther)
}

// renderGameLists renders the overview of the lists of the signed-in user with status. It fills page.Lists.
func (server *Server) renderGameLists(w http.ResponseWriter, r *http.Request, status int, page gameListsPage) {
	lists, err := server.store.ListGameLists(r.Context(), currentUser(r).ID)
	if err != nil {
		server.renderFailure(w, r, "list lists", err)
		return
	}
	page.Lists = lists
	server.renderComponent(w, r, status, gameListsView(page))
}

// gameListPage is the data for gameListView: the list, its filtered and sorted games, the function that gives the card
// detail of a game, and the sort form. ListEmpty is whether the list has no games before the filter. ReturnURL is the
// URL of the page with its filter and sort, which the remove forms send as next. Selecting is select mode, with the
// link that switches it and the URL of the form that removes the selected games. Name and Description are the values of
// the edit form, and EditError is the message of a failed edit.
type gameListPage struct {
	List            dbgen.GameList
	Games           []database.GameListEntry
	CardDetail      func(database.GameListEntry) cardDetail
	ListEmpty       bool
	SortForm        sortFormData
	ReturnURL       string
	Selecting       bool
	SelectToggleURL string
	RemoveURL       string
	Name            string
	Description     string
	EditError       string
}

// handleGameList renders the page of a list of the signed-in user. It reads path value listID and query values q,
// sort, order and select (see parseGameListQuery). It returns 400 for an invalid query value, and 404 for an invalid
// listID or a list that the user does not have.
func (server *Server) handleGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := server.pathID(w, r, "listID")
	if !ok {
		return
	}

	query, ok := parseGameListQuery(listID, r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid filter or sort")
		return
	}

	server.renderGameList(w, r, http.StatusOK, query, gameListPage{})
}

// handleUpdateGameList changes the name and the description of a list of the signed-in user. It reads path value
// listID and form values name and description (optional), and redirects to the page of the list. The current values
// count as success.
func (server *Server) handleUpdateGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := server.pathID(w, r, "listID")
	if !ok {
		return
	}

	details, problem := gameListDetailsFromForm(r)
	query, _ := parseGameListQuery(listID, nil)

	if problem != "" {
		server.renderGameList(w, r, http.StatusBadRequest, query, gameListPage{
			Name:        details.Name,
			Description: derefOrZero(details.Description),
			EditError:   problem,
		})
		return
	}

	err := server.store.UpdateGameList(r.Context(), currentUser(r).ID, listID, details)
	if err != nil {
		if errors.Is(err, database.ErrGameListNameTaken) {
			server.renderGameList(w, r, http.StatusBadRequest, query, gameListPage{
				Name:        details.Name,
				Description: derefOrZero(details.Description),
				EditError:   "You already have a list with this name",
			})
			return
		}
		server.renderFailure(w, r, "update list", err)
		return
	}

	http.Redirect(w, r, gameListURL(listID), http.StatusSeeOther)
}

// handleDeleteGameList deletes a list of the signed-in user. The games stay in the library and the wishlist. It
// reads path value listID, and redirects to the overview of the lists. A list that does not exist counts as success.
func (server *Server) handleDeleteGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := server.pathID(w, r, "listID")
	if !ok {
		return
	}

	err := server.store.DeleteGameList(r.Context(), currentUser(r).ID, listID)
	if err != nil {
		server.renderFailure(w, r, "delete list", err)
		return
	}

	http.Redirect(w, r, "/lists", http.StatusSeeOther)
}

// handleRemoveGamesFromGameList removes several games from a list of the signed-in user, see
// database.Store.RemoveFromGameList. It reads path value listID, query values q, sort, order and select (the list
// page to return to, see parseGameListQuery), and form value igdb_id (repeatable, at least one). It redirects to the
// list page with the same filter and sort, outside select mode. Games that are not in the list count as success.
func (server *Server) handleRemoveGamesFromGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := server.pathID(w, r, "listID")
	if !ok {
		return
	}

	query, ok := parseGameListQuery(listID, r.URL.Query())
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

	err := server.store.RemoveFromGameList(r.Context(), currentUser(r).ID, listID, igdbIDs)
	if err != nil {
		server.renderFailure(w, r, "remove games from list", err)
		return
	}

	query.Selecting = false
	http.Redirect(w, r, query.URL(), http.StatusSeeOther)
}

// renderGameList renders the page of the list in query with status. It fills the list, the games filtered and
// sorted by query, CardDetail, ListEmpty, the sort form, ReturnURL and the select mode fields. Without an edit error, it
// fills Name and Description with the values of the list. It answers 404 if the signed-in user has no list with the ID
// of query.
func (server *Server) renderGameList(w http.ResponseWriter, r *http.Request, status int, query gameListQuery, page gameListPage) {
	ctx := r.Context()
	userID := currentUser(r).ID

	list, err := server.store.GetGameList(ctx, userID, query.ListID)
	if err != nil {
		server.renderFailure(w, r, "get list", err)
		return
	}

	entries, err := server.store.ListGameListEntries(ctx, userID, query.ListID)
	if err != nil {
		server.renderFailure(w, r, "list games of list", err)
		return
	}

	page.List = list
	page.ListEmpty = len(entries) == 0
	page.Games = gameListSorts.Apply(entries, query.listQuery)
	page.CardDetail = gameListSorts.CardDetail(query.Sort, userLocation(currentUser(r)))
	page.SortForm = gameListSorts.Form(gameListURL(list.ID), query.listQuery, query.OrderToggleURL())
	page.ReturnURL = query.URL()
	page.Selecting = query.Selecting
	page.SelectToggleURL = query.SelectToggleURL()
	page.RemoveURL = query.RemoveURL()

	if page.EditError == "" {
		page.Name = list.Name
		page.Description = derefOrZero(list.Description)
	}

	server.renderComponent(w, r, status, gameListView(page))
}

// handleAddToGameList adds a game to a list of the signed-in user, see database.Store.AddToGameList. It reads path
// value igdbID and form values list_id and next (optional). It redirects to next if next is a local path (see
// nextPath), and to the lists section of the game page without next. A game that is already in the list counts as
// success.
func (server *Server) handleAddToGameList(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	listID, ok := formOptionalPositiveInt(r, "list_id")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list")
		return
	}
	if listID == nil {
		server.renderError(w, r, http.StatusBadRequest, "Choose a list")
		return
	}

	game, err := server.igdbClient.GameByID(r.Context(), igdbID)
	if err != nil {
		server.renderFailure(w, r, "fetch game", err)
		return
	}

	now := server.now().UTC()
	err = server.store.AddToGameList(
		r.Context(),
		currentUser(r).ID,
		*listID,
		catalogGameFromIGDB(game),
		now,
	)
	if err != nil {
		server.renderFailure(w, r, "add to list", err)
		return
	}

	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)+"#lists"), http.StatusSeeOther)
}

// handleRemoveFromGameList removes a game from a list of the signed-in user. It reads path values igdbID and listID
// and form value next (optional). It redirects to next if next is a local path (see nextPath), and to the lists
// section of the game page without next. A game that is not in the list counts as success.
func (server *Server) handleRemoveFromGameList(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	listID, ok := server.pathID(w, r, "listID")
	if !ok {
		return
	}

	err := server.store.RemoveFromGameList(r.Context(), currentUser(r).ID, listID, []int64{igdbID})
	if err != nil {
		server.renderFailure(w, r, "remove from list", err)
		return
	}

	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)+"#lists"), http.StatusSeeOther)
}

// gameListDetailsFromForm returns the list details from form values name and description, with the spaces around
// them removed. An empty description gives a nil Description. problem is the message for a value that breaks the
// rules, or "" if both values are valid.
func gameListDetailsFromForm(r *http.Request) (details database.GameListDetails, problem string) {
	name := strings.TrimSpace(r.PostFormValue("name"))
	description := strings.TrimSpace(r.PostFormValue("description"))

	details = database.GameListDetails{
		Name:        name,
		Description: ptrIfNonZero(description),
	}

	if name == "" {
		return details, "Enter a name for the list"
	}
	if utf8.RuneCountInString(name) > maxGameListNameLength {
		return details, "Use at most 100 characters for the name"
	}
	if utf8.RuneCountInString(description) > maxGameListDescriptionLength {
		return details, "Use at most 1,000 characters for the description"
	}

	return details, ""
}

// gameListQuery holds the list ID and the query values of a list page: the shared values (see listQuery), and
// select mode.
type gameListQuery struct {
	ListID int64
	listQuery
	Selecting bool
}

// parseGameListQuery returns the query of the list page of listID from values. It reads q, sort and order
// (see listSort.Parse), and select (true for select mode, or empty). ok is false if a value is unknown.
func parseGameListQuery(listID int64, values url.Values) (gameListQuery, bool) {
	list, ok := gameListSorts.Parse(values)
	if !ok {
		return gameListQuery{}, false
	}

	selecting, ok := parseSelecting(values)
	if !ok {
		return gameListQuery{}, false
	}

	return gameListQuery{
		ListID:    listID,
		listQuery: list,
		Selecting: selecting,
	}, true
}

// URL returns the list page URL for q, with select=true in select mode.
func (q gameListQuery) URL() string {
	values := q.sharedValues()
	if q.Selecting {
		values.Set("select", "true")
	}
	return gameListURL(q.ListID) + "?" + values.Encode()
}

// OrderToggleURL returns the list page URL for q with the order reversed. q is not changed.
func (q gameListQuery) OrderToggleURL() string {
	next := q
	next.Sort.Order = q.Sort.Order.Reverse()
	return next.URL()
}

// SelectToggleURL returns the list page URL for q with select mode switched on or off. q is not changed.
func (q gameListQuery) SelectToggleURL() string {
	next := q
	next.Selecting = !q.Selecting
	return next.URL()
}

// RemoveURL returns the URL that removes the selected games from the list of q. Its query is the list page to return
// to after the remove, without select mode.
func (q gameListQuery) RemoveURL() string {
	return gameListURL(q.ListID) + "/remove?" + q.sharedValues().Encode()
}

// gameListURL returns the path of the page of the list with the given ID.
func gameListURL(listID int64) string {
	return fmt.Sprintf("/lists/%d", listID)
}
