package server

import (
	"cmp"
	"net/url"
	"slices"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// gameListSort is the type for sorting the games of a list.
type gameListSort string

// The possible values for gameListSort.
const (
	gameListSortAdded    gameListSort = "added"
	gameListSortTitle    gameListSort = "title"
	gameListSortReleased gameListSort = "released"
)

// gameListSorts contains all possible list sorts.
var gameListSorts = []gameListSort{
	gameListSortAdded,
	gameListSortTitle,
	gameListSortReleased,
}

// Valid reports whether s is a known list sort.
func (s gameListSort) Valid() bool {
	return slices.Contains(gameListSorts, s)
}

// DefaultOrder returns the order for s when the URL has no order: descending (newest first) for the added date,
// ascending for the title and the release date.
func (s gameListSort) DefaultOrder() sortOrder {
	switch s {
	case gameListSortReleased, gameListSortTitle:
		return sortOrderAsc
	case gameListSortAdded:
		return sortOrderDesc
	default:
		return sortOrderAsc
	}
}

// gameListSortOption is one option of the list sort select, with a value and a label.
type gameListSortOption struct {
	Value gameListSort
	Label string
}

// gameListSortOptions returns all list sort options, in the order of the select.
func gameListSortOptions() []gameListSortOption {
	return []gameListSortOption{
		{Value: gameListSortAdded, Label: "Date added"},
		{Value: gameListSortTitle, Label: "Title"},
		{Value: gameListSortReleased, Label: "Release date"},
	}
}

// gameListQuery holds the list ID and the query values of a list page: the sort, the sort order and select mode.
type gameListQuery struct {
	ListID    int64
	Sort      gameListSort
	Order     sortOrder
	Selecting bool
}

// parseGameListQuery returns the query of the list page of listID from values. An empty sort gives
// gameListSortAdded, an empty order gives the default order of the sort, and select is true for select mode or
// empty. ok is false for an unknown sort, order or select value.
func parseGameListQuery(listID int64, values url.Values) (gameListQuery, bool) {
	sort := gameListSort(values.Get("sort"))
	if sort == "" {
		sort = gameListSortAdded
	}
	if !sort.Valid() {
		return gameListQuery{}, false
	}

	order := sortOrder(values.Get("order"))
	if order == "" {
		order = sort.DefaultOrder()
	}
	if !order.Valid() {
		return gameListQuery{}, false
	}

	selecting := values.Get("select")
	if selecting != "" && selecting != "true" {
		return gameListQuery{}, false
	}

	return gameListQuery{
		ListID:    listID,
		Sort:      sort,
		Order:     order,
		Selecting: selecting == "true",
	}, true
}

// values returns the sort and the order of q as query values.
func (q gameListQuery) values() url.Values {
	values := url.Values{}
	values.Set("sort", string(q.Sort))
	values.Set("order", string(q.Order))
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
	next.Order = q.Order.Reverse()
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

// sortGameList sorts entries in place by sort in the given order and returns them. Games without a release date
// are last in both orders. Ties are decided by title, then IGDB ID, both ascending.
func sortGameList(
	entries []database.GameListEntry,
	sort gameListSort,
	order sortOrder,
) []database.GameListEntry {
	var primarySort func(a, b database.GameListEntry) int
	switch sort {
	case gameListSortReleased:
		primarySort = func(a, b database.GameListEntry) int {
			return compareDatesNilLast(a.Game.ReleasedAt, b.Game.ReleasedAt, order)
		}
	case gameListSortAdded:
		primarySort = func(a, b database.GameListEntry) int {
			return order.Apply(a.AddedAt.Compare(b.AddedAt))
		}
	default:
		primarySort = func(a, b database.GameListEntry) int {
			return order.Apply(cmp.Compare(a.Game.Title, b.Game.Title))
		}
	}

	slices.SortFunc(entries, func(a, b database.GameListEntry) int {
		return cmp.Or(
			primarySort(a, b),
			cmp.Compare(a.Game.Title, b.Game.Title),
			cmp.Compare(a.Game.IgdbID, b.Game.IgdbID),
		)
	})
	return entries
}
