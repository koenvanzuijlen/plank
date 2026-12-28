package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/koenvanzuijlen/plank/internal/database"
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

// searchPageSize is the number of results on one search page.
const searchPageSize = 24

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
			server.renderFailure(w, r, "list user game states", err)
			return
		}
		page.Results = searchResults(pageGames, states)

		gameLists, err := server.store.ListGameListsWithoutGames(r.Context(), currentUser(r).ID)
		if err != nil {
			server.renderFailure(w, r, "list lists", err)
			return
		}
		page.GameLists = gameLists
	}

	server.renderComponent(w, r, http.StatusOK, searchView(page))
}

// searchQuery holds the query values of the search page: the search text and the page, counted from 1.
type searchQuery struct {
	Text string
	Page int
}

// parseSearchQuery returns the query of the search page from values. An empty page gives page 1. ok is false for a
// page that isn't a positive integer.
func parseSearchQuery(values url.Values) (searchQuery, bool) {
	text := values.Get("q")
	pageStr := values.Get("page")

	page := 1
	if pageStr != "" {
		var err error
		page, err = strconv.Atoi(pageStr)
		if err != nil || page < 1 {
			return searchQuery{}, false
		}
	}

	return searchQuery{
		Text: text,
		Page: page,
	}, true
}

// searchURL returns the path of a page of the search for text. Page 1 has no page value, so its path is the path that
// the search form sends.
func searchURL(text string, page int) string {
	values := url.Values{"q": {text}}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	return "/search?" + values.Encode()
}

// pageCount returns the number of pages that total items fill when each page holds size items. 0 items give 0 pages.
func pageCount(total, size int) int {
	return (total + size - 1) / size
}

// pageItems returns the items of page (counted from 1) when each page holds size items. A page after the last page
// gives nil.
func pageItems[T any](items []T, page, size int) []T {
	start := (page - 1) * size
	if start >= len(items) {
		return nil
	}
	end := min(start+size, len(items))
	return items[start:end]
}

// searchResult is one result of the search page: the game from IGDB and the state of the game for the user.
type searchResult struct {
	Game  igdb.Game
	State database.UserGameState
}

// CanAddToLibrary reports whether "Add to library" changes something: the game is not in the library yet.
func (r searchResult) CanAddToLibrary() bool {
	return !r.State.InLibrary
}

// CanAddToWishlist reports whether "Add to wishlist" changes something: the game is neither in the library nor on the
// wishlist.
func (r searchResult) CanAddToWishlist() bool {
	return !r.State.InLibrary && !r.State.Wishlisted
}

// searchResults combines the IGDB games of a search page with their state from states, in the same order.
func searchResults(games []igdb.Game, states map[int64]database.UserGameState) []searchResult {
	result := make([]searchResult, len(games))
	for i, game := range games {
		result[i] = searchResult{
			Game:  game,
			State: states[game.ID],
		}
	}
	return result
}

// searchResultID returns the id of the search result of the game with igdbID, for example "result-1942". The add
// forms of the result return to it.
func searchResultID(igdbID int64) string {
	return "result-" + strconv.FormatInt(igdbID, 10)
}

// searchPanelID returns the id of a popover of a search result: panel, a dash and the IGDB ID, for example
// "library-1942".
func searchPanelID(panel string, igdbID int64) string {
	return fmt.Sprintf("%s-%d", panel, igdbID)
}
