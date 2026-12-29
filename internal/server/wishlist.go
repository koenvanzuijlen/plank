package server

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// wishlistSorts are the sorts of the wishlist page.
var wishlistSorts = listSort[database.WishlistEntry]{
	Game: func(e database.WishlistEntry) dbgen.Game {
		return e.Game
	},
	Fields: []sortField[database.WishlistEntry]{
		{
			Value:        "released",
			Label:        "Release date",
			DefaultOrder: sortOrderAsc,
			Compare: func(a, b database.WishlistEntry, order sortOrder) int {
				return compareNilLast(a.Game.ReleasedAt, b.Game.ReleasedAt, time.Time.Compare, order)
			},
			Detail: nil,
		}, {
			Value:        "title",
			Label:        "Title",
			DefaultOrder: sortOrderAsc,
			Compare:      nil,
			Detail:       nil,
		},
		addedSort(func(e database.WishlistEntry) time.Time { return e.AddedAt }),
	},
}

// wishlistPage represents the data needed to render the wishlist page: the filtered and sorted games, the function that
// gives the card detail of a game, whether the wishlist has no games before the filter, all genres in the catalog with
// the selected genre IGDB ID (0 for all genres), and the sort form.
type wishlistPage struct {
	Games         []database.WishlistEntry
	CardDetail    func(database.WishlistEntry) cardDetail
	WishlistEmpty bool
	Genres        []dbgen.Genre
	Genre         int64
	SortForm      sortFormData
}

// handleWishlist renders the wishlist page with the wishlisted games. It reads query values genre, q, sort and
// order (see parseWishlistQuery), and returns 400 for an unknown value or an unknown genre.
func (server *Server) handleWishlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query, ok := parseWishlistQuery(r.URL.Query())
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

	wishlistedGames, err := server.store.ListWishlist(ctx, currentUser(r).ID)
	if err != nil {
		server.renderFailure(w, r, "list wishlisted games", err)
		return
	}
	wishlistEmpty := len(wishlistedGames) == 0

	if query.Genre != 0 {
		gameIDs, err := server.store.ListGameIDsWithGenre(ctx, query.Genre)
		if err != nil {
			server.renderFailure(w, r, "list games by genre", err)
			return
		}
		wishlistedGames = filterByGenre(wishlistedGames, func(g database.WishlistEntry) int64 {
			return g.Game.ID
		}, gameIDs)
	}

	wishlistedGames = wishlistSorts.Apply(wishlistedGames, query.listQuery)

	server.renderComponent(w, r, http.StatusOK, wishlistView(wishlistPage{
		Games:         wishlistedGames,
		CardDetail:    wishlistSorts.CardDetail(query.Sort, userLocation(currentUser(r))),
		WishlistEmpty: wishlistEmpty,
		Genres:        genres,
		Genre:         query.Genre,
		SortForm:      wishlistSorts.Form("/wishlist", query.listQuery, query.OrderToggleURL()),
	}))
}

// handleAddToWishlist adds a game to the wishlist. It reads path value igdbID and form value next (optional). It
// redirects to next if next is a local path (see nextPath), and to the game's page without next. A game that is
// already in the library or on the wishlist counts as success.
func (server *Server) handleAddToWishlist(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	game, err := server.igdbClient.GameByID(r.Context(), igdbID)
	if err != nil {
		server.renderFailure(w, r, "fetch game", err)
		return
	}

	if !game.GameType.Standalone() {
		server.renderError(w, r, http.StatusBadRequest, "This game type can't be added to the library")
		return
	}

	now := server.now().UTC()
	err = server.store.AddToWishlist(
		r.Context(),
		currentUser(r).ID,
		catalogGameFromIGDB(game),
		now,
	)
	if err != nil {
		server.renderFailure(w, r, "add to wishlist", err)
		return
	}
	http.Redirect(w, r, formNextPath(r, gameURL(igdbID)), http.StatusSeeOther)
}

// handleRemoveFromWishlist removes a game from the wishlist. It reads path value igdbID and redirects to the home page.
// A game that isn't on the wishlist counts as success and is left as it is.
func (server *Server) handleRemoveFromWishlist(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	err := server.store.RemoveFromWishlist(r.Context(), currentUser(r).ID, igdbID)
	if err != nil {
		server.renderFailure(w, r, "remove from wishlist", err)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// wishlistQuery holds the query values of the wishlist page: the genre IGDB ID (0 for all genres), and the shared
// values (see listQuery).
type wishlistQuery struct {
	Genre int64
	listQuery
}

// parseWishlistQuery returns the wishlist query in values. It reads genre (the IGDB ID of a genre, or empty for all
// genres), and q, sort and order (see listSort.Parse). ok is false if a value is unknown.
func parseWishlistQuery(values url.Values) (query wishlistQuery, ok bool) {
	genre, ok := parseGenreID(values.Get("genre"))
	if !ok {
		return wishlistQuery{}, false
	}

	list, ok := wishlistSorts.Parse(values)
	if !ok {
		return wishlistQuery{}, false
	}

	return wishlistQuery{
		Genre:     genre,
		listQuery: list,
	}, true
}

// URL returns the wishlist page URL for q. A query without a genre has no genre value.
func (q wishlistQuery) URL() string {
	values := q.sharedValues()
	if q.Genre != 0 {
		values.Set("genre", strconv.FormatInt(q.Genre, 10))
	}
	return "/wishlist?" + values.Encode()
}

// OrderToggleURL returns the wishlist page URL for q with the order reversed. q is not changed.
func (q wishlistQuery) OrderToggleURL() string {
	next := q
	next.Sort.Order = q.Sort.Order.Reverse()
	return next.URL()
}
