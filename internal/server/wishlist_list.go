package server

import (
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
			Date:         func(e database.WishlistEntry) *time.Time { return e.Game.ReleasedAt },
		}, {
			Value:        "title",
			Label:        "Title",
			DefaultOrder: sortOrderAsc,
			Date:         nil,
		}, {
			Value:        "added",
			Label:        "Date added",
			DefaultOrder: sortOrderDesc,
			Date:         func(e database.WishlistEntry) *time.Time { return &e.AddedAt },
		},
	},
}

// wishlistQuery holds the query values of the wishlist page: the genre IGDB ID (0 for all genres), and the sort with
// its order.
type wishlistQuery struct {
	Genre int64
	Sort  sortSelection
}

// URL returns the wishlist page URL for q. A query without a genre has no genre value.
func (q wishlistQuery) URL() string {
	values := url.Values{}
	if q.Genre != 0 {
		values.Set("genre", strconv.FormatInt(q.Genre, 10))
	}
	values.Set("sort", q.Sort.Field)
	values.Set("order", string(q.Sort.Order))
	return "/wishlist?" + values.Encode()
}

// OrderToggleURL returns the wishlist page URL for q with the order reversed. q is not changed.
func (q wishlistQuery) OrderToggleURL() string {
	next := q
	next.Sort.Order = q.Sort.Order.Reverse()
	return next.URL()
}

// parseWishlistQuery returns the wishlist query in values. It reads genre (the IGDB ID of a genre, or empty for all
// genres), and sort and order (see wishlistSorts). ok is false if a value is unknown.
func parseWishlistQuery(values url.Values) (query wishlistQuery, ok bool) {
	genre, ok := parseGenreID(values.Get("genre"))
	if !ok {
		return wishlistQuery{}, false
	}

	sort, ok := wishlistSorts.Parse(values)
	if !ok {
		return wishlistQuery{}, false
	}

	return wishlistQuery{
		Genre: genre,
		Sort:  sort,
	}, true
}
