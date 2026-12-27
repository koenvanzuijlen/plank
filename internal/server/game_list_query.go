package server

import (
	"net/url"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// gameListSorts are the sorts of a list page.
var gameListSorts = listSort[database.GameListEntry]{
	Game: func(e database.GameListEntry) dbgen.Game {
		return e.Game
	},
	Fields: []sortField[database.GameListEntry]{
		{
			Value:        "added",
			Label:        "Date added",
			DefaultOrder: sortOrderDesc,
			Date:         func(e database.GameListEntry) *time.Time { return &e.AddedAt },
		}, {
			Value:        "title",
			Label:        "Title",
			DefaultOrder: sortOrderAsc,
			Date:         nil,
		}, {
			Value:        "released",
			Label:        "Release date",
			DefaultOrder: sortOrderAsc,
			Date:         func(e database.GameListEntry) *time.Time { return e.Game.ReleasedAt },
		},
	},
}

// gameListQuery holds the list ID and the query values of a list page: the sort with its order, and select mode.
type gameListQuery struct {
	ListID    int64
	Sort      sortSelection
	Selecting bool
}

// parseGameListQuery returns the query of the list page of listID from values. It reads sort and order
// (see gameListSorts), and select (true for select mode, or empty). ok is false if a value is unknown.
func parseGameListQuery(listID int64, values url.Values) (gameListQuery, bool) {
	sort, ok := gameListSorts.Parse(values)
	if !ok {
		return gameListQuery{}, false
	}

	selecting := values.Get("select")
	if selecting != "" && selecting != "true" {
		return gameListQuery{}, false
	}

	return gameListQuery{
		ListID:    listID,
		Sort:      sort,
		Selecting: selecting == "true",
	}, true
}

// values returns the sort and the order of q as query values.
func (q gameListQuery) values() url.Values {
	values := url.Values{}
	values.Set("sort", q.Sort.Field)
	values.Set("order", string(q.Sort.Order))
	return values
}

// URL returns the list page URL for q, with select=true in select mode.
func (q gameListQuery) URL() string {
	values := q.values()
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
	return gameListURL(q.ListID) + "/remove?" + q.values().Encode()
}
