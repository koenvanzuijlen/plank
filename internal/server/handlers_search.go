package server

import (
	"net/http"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// searchState is the state of the search page: no query yet, no results, results, or a failed search.
type searchState string

// The possible values for searchState.
const (
	searchStateInitial   searchState = "initial"
	searchStateNoResults searchState = "no_results"
	searchStateResults   searchState = "results"
	searchStateError     searchState = "error"
)

// searchPage is the data for searchView: the state of the search, the query, the page of results or the error
// message, the lists of the user for the add forms, and ReturnURL, the URL of the page, which the add forms send as
// next. ResultCount is the number of results of all pages. FirstResultNumber is the number of the first result of the
// page, counted from 1. PreviousURL and NextURL are the paths of the pages around the page; they are empty on the
// first and the last page.
type searchPage struct {
	State             searchState
	Query             string
	Results           []searchResult
	Error             string
	GameLists         []dbgen.GameList
	ReturnURL         string
	Page              int
	PageCount         int
	ResultCount       int
	FirstResultNumber int
	PreviousURL       string
	NextURL           string
}

// handleSearch renders the search page. It reads the optional query values q and page, searches IGDB when q is set,
// and shows the page of results, 24 per page, each with its state in the library and on the wishlist of the user.
// With results, it also loads the lists of the user for the add forms. It answers 400 for a page that isn't a
// positive integer, and 404 for a page after the last page of results.
func (server *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query, ok := parseSearchQuery(r.URL.Query())
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid page")
		return
	}

	var games []igdb.Game
	var errorMessage string
	state := searchStateInitial

	if query.Text != "" {
		var err error
		games, err = server.igdbClient.SearchGames(r.Context(), query.Text)
		if err != nil {
			server.logger.Error("game search failed", "error", err)
			errorMessage = "Game search failed"
			state = searchStateError
		} else if len(games) > 0 {
			state = searchStateResults
		} else {
			state = searchStateNoResults
		}
	}

	page := searchPage{
		State:     state,
		Query:     query.Text,
		Error:     errorMessage,
		ReturnURL: searchURL(query.Text, query.Page),
	}

	if state == searchStateResults {
		pages := pageCount(len(games), searchPageSize)
		page.PageCount = pages
		if query.Page > pages {
			server.renderError(w, r, http.StatusNotFound, "Page not found")
			return
		}
		page.Page = query.Page
		page.ResultCount = len(games)
		page.FirstResultNumber = (query.Page-1)*searchPageSize + 1
		if query.Page > 1 {
			page.PreviousURL = searchURL(query.Text, query.Page-1)
		}
		if query.Page < pages {
			page.NextURL = searchURL(query.Text, query.Page+1)
		}

		pageGames := pageItems(games, query.Page, searchPageSize)
		igdbIDs := make([]int64, 0, len(pageGames))
		for _, game := range pageGames {
			igdbIDs = append(igdbIDs, game.ID)
		}
		states, err := server.store.ListUserGameStates(r.Context(), currentUser(r).ID, igdbIDs)
		if err != nil {
			server.logger.Error("failed to list user game states", "error", err)
			server.renderServerError(w, r)
			return
		}
		page.Results = searchResults(pageGames, states)

		gameLists, err := server.store.ListGameListsWithoutGames(r.Context(), currentUser(r).ID)
		if err != nil {
			server.logger.Error("failed to list lists", "error", err)
			server.renderServerError(w, r)
			return
		}
		page.GameLists = gameLists
	}

	server.renderComponent(w, r, http.StatusOK, searchView(page))
}
