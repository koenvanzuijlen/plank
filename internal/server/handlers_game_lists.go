package server

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// The maximum lengths of the name and the description of a list, in characters.
const (
	maxGameListNameLength        = 100
	maxGameListDescriptionLength = 1_000
)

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

// gameListPage is the data for gameListView: the list, its sorted games, the current and available sorts, and the
// order with the link that reverses it. ReturnURL is the URL of the page with its sort, which the remove forms
// send as next. Selecting is select mode, with the link that switches it and the URL of the form that removes the
// selected games. Name and Description are the values of the edit form, and EditError is the message of a failed
// edit.
type gameListPage struct {
	List            dbgen.GameList
	Games           []dbgen.ListGameListEntriesRow
	Sort            gameListSort
	SortOptions     []gameListSortOption
	Order           sortOrder
	OrderToggleURL  string
	ReturnURL       string
	Selecting       bool
	SelectToggleURL string
	RemoveURL       string
	Name            string
	Description     string
	EditError       string
}

// renderGameList renders the page of the list in query with status. It fills the list, the games sorted by query,
// the sort fields, ReturnURL and the select mode fields. Without an edit error, it fills Name and Description with the values of the list.
// It answers 404 if the signed-in user has no list with the ID of query.
func (server *Server) renderGameList(w http.ResponseWriter, r *http.Request, status int, query gameListQuery, page gameListPage) {
	ctx := r.Context()
	userID := currentUser(r).ID

	list, err := server.store.GetGameList(ctx, userID, query.ListID)
	if err != nil {
		if errors.Is(err, database.ErrGameListNotFound) {
			server.renderError(w, r, http.StatusNotFound, "List not found")
			return
		}
		server.logger.Error("failed to get list", "error", err)
		server.renderServerError(w, r)
		return
	}

	entries, err := server.store.ListGameListEntries(ctx, userID, query.ListID)
	if err != nil {
		server.logger.Error("failed to list games of list", "error", err)
		server.renderServerError(w, r)
		return
	}

	page.List = list
	page.Games = sortGameList(entries, query.Sort, query.Order)
	page.Sort = query.Sort
	page.Order = query.Order
	page.SortOptions = gameListSortOptions()
	page.OrderToggleURL = query.OrderToggleURL()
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

// handleGameList renders the page of a list of the signed-in user. It reads path value listID and query values sort
// (default added), order (asc or desc; default from gameListSort.DefaultOrder) and select (true for select mode, or
// empty). It returns 400 for an invalid value, and 404 for a list that the user does not have.
func (server *Server) handleGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(r, "listID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list ID")
		return
	}

	query, ok := parseGameListQuery(listID, r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid sort or order")
		return
	}

	server.renderGameList(w, r, http.StatusOK, query, gameListPage{})
}

// handleUpdateGameList changes the name and the description of a list of the signed-in user. It reads path value
// listID and form values name and description (optional), and redirects to the page of the list. The current values
// count as success.
func (server *Server) handleUpdateGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(r, "listID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list ID")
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
		if errors.Is(err, database.ErrGameListNotFound) {
			server.renderError(w, r, http.StatusNotFound, "List not found")
			return
		}
		if errors.Is(err, database.ErrGameListNameTaken) {
			server.renderGameList(w, r, http.StatusBadRequest, query, gameListPage{
				Name:        details.Name,
				Description: derefOrZero(details.Description),
				EditError:   "You already have a list with this name",
			})
			return
		}
		server.logger.Error("failed to update list", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, gameListURL(listID), http.StatusSeeOther)
}

// handleDeleteGameList deletes a list of the signed-in user. The games stay in the library and the wishlist. It
// reads path value listID, and redirects to the overview of the lists. A list that does not exist counts as success.
func (server *Server) handleDeleteGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(r, "listID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list ID")
		return
	}

	err := server.store.DeleteGameList(r.Context(), currentUser(r).ID, listID)
	if err != nil {
		server.logger.Error("failed to delete list", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, "/lists", http.StatusSeeOther)
}

// gameListsPage is the data for gameListsView: the lists of the user with their summaries, and the values and the
// message of a failed create.
type gameListsPage struct {
	Lists       []database.GameListSummary
	Name        string
	Description string
	Error       string
}

// renderGameLists renders the overview of the lists of the signed-in user with status. It fills page.Lists.
func (server *Server) renderGameLists(w http.ResponseWriter, r *http.Request, status int, page gameListsPage) {
	lists, err := server.store.ListGameLists(r.Context(), currentUser(r).ID)
	if err != nil {
		server.logger.Error("failed to list lists", "error", err)
		server.renderServerError(w, r)
		return
	}
	page.Lists = lists
	server.renderComponent(w, r, status, gameListsView(page))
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
		server.logger.Error("failed to create list", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, gameListURL(list.ID), http.StatusSeeOther)
}

// handleAddToGameList adds a game to a list of the signed-in user, see database.Store.AddToGameList. It reads path
// value igdbID and form values list_id and next (optional). It redirects to next if next is a local path (see
// nextPath), and to the lists section of the game page without next. A game that is already in the list counts as
// success.
func (server *Server) handleAddToGameList(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := pathID(r, "igdbID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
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

	now := server.now().UTC()
	err = server.store.AddToGameList(
		r.Context(),
		currentUser(r).ID,
		*listID,
		catalogGameFromIGDB(game),
		now,
	)
	if err != nil {
		if errors.Is(err, database.ErrGameListNotFound) {
			server.renderError(w, r, http.StatusNotFound, "List not found")
			return
		}
		server.logger.Error("failed to add to list", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)+"#lists"), http.StatusSeeOther)
}

// handleRemoveFromGameList removes a game from a list of the signed-in user. It reads path values igdbID and listID
// and form value next (optional). It redirects to next if next is a local path (see nextPath), and to the lists
// section of the game page without next. A game that is not in the list counts as success.
func (server *Server) handleRemoveFromGameList(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := pathID(r, "igdbID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid IGDB ID")
		return
	}

	listID, ok := pathID(r, "listID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list ID")
		return
	}

	err := server.store.RemoveFromGameList(r.Context(), currentUser(r).ID, listID, []int64{igdbID})
	if err != nil {
		server.logger.Error("failed to remove from list", "error", err)
		server.renderServerError(w, r)
		return
	}

	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)+"#lists"), http.StatusSeeOther)
}

// handleRemoveGamesFromGameList removes several games from a list of the signed-in user, see
// database.Store.RemoveFromGameList. It reads path value listID, query values sort, order and select (the list page
// to return to, see parseGameListQuery), and form value igdb_id (repeatable, at least one). It redirects to the list
// page with the same sort, outside select mode. Games that are not in the list count as success.
func (server *Server) handleRemoveGamesFromGameList(w http.ResponseWriter, r *http.Request) {
	listID, ok := pathID(r, "listID")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid list ID")
		return
	}

	query, ok := parseGameListQuery(listID, r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid sort or order")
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
		server.logger.Error("failed to remove games from list", "error", err)
		server.renderServerError(w, r)
		return
	}

	query.Selecting = false
	http.Redirect(w, r, query.URL(), http.StatusSeeOther)
}
