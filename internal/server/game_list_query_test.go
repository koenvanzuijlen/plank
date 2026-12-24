package server

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestGameListSortDefaultOrder checks the order of each list sort when the URL has no order.
func TestGameListSortDefaultOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		sort gameListSort
		want sortOrder
	}{
		{sort: "added", want: "desc"},
		{sort: "title", want: "asc"},
		{sort: "released", want: "asc"},
	}

	for _, tt := range tests {
		if got := tt.sort.DefaultOrder(); got != tt.want {
			t.Errorf("gameListSort(%q).DefaultOrder() = %q, want %q", tt.sort, got, tt.want)
		}
	}
}

// TestParseGameListQuery checks the defaults of the list page query, select mode, and that unknown values are
// rejected.
func TestParseGameListQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query         string
		wantOK        bool
		wantSort      gameListSort
		wantOrder     sortOrder
		wantSelecting bool
	}{
		{query: "", wantOK: true, wantSort: "added", wantOrder: "desc", wantSelecting: false},
		{query: "sort=title", wantOK: true, wantSort: "title", wantOrder: "asc", wantSelecting: false},
		{query: "sort=released&order=desc", wantOK: true, wantSort: "released", wantOrder: "desc", wantSelecting: false},
		{query: "sort=bogus", wantOK: false},
		{query: "order=bogus", wantOK: false},
		{query: "select=true", wantOK: true, wantSort: "added", wantOrder: "desc", wantSelecting: true},
		{query: "select=yes", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := parseGameListQuery(5, values)
			if ok != tt.wantOK {
				t.Fatalf("parseGameListQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			want := gameListQuery{ListID: 5, Sort: tt.wantSort, Order: tt.wantOrder, Selecting: tt.wantSelecting}
			if got != want {
				t.Errorf("parseGameListQuery(%q) = %+v, want %+v", tt.query, got, want)
			}
		})
	}
}

// TestGameListQueryURL checks the URLs that a list page query builds, in and outside select mode.
func TestGameListQueryURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		query  gameListQuery
		method func(gameListQuery) string
		want   string
	}{
		{
			name:   "URL",
			query:  gameListQuery{ListID: 5, Sort: "added", Order: "desc", Selecting: false},
			method: gameListQuery.URL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "URL in select mode",
			query:  gameListQuery{ListID: 5, Sort: "title", Order: "asc", Selecting: true},
			method: gameListQuery.URL,
			want:   "/lists/5?order=asc&select=true&sort=title",
		},
		{
			name:   "order toggle",
			query:  gameListQuery{ListID: 5, Sort: "title", Order: "asc", Selecting: false},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&sort=title",
		},
		{
			name:   "order toggle in select mode",
			query:  gameListQuery{ListID: 5, Sort: "title", Order: "asc", Selecting: true},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=title",
		},
		{
			name:   "select on",
			query:  gameListQuery{ListID: 5, Sort: "added", Order: "desc", Selecting: false},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=added",
		},
		{
			name:   "select off",
			query:  gameListQuery{ListID: 5, Sort: "added", Order: "desc", Selecting: true},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "remove",
			query:  gameListQuery{ListID: 5, Sort: "title", Order: "asc", Selecting: true},
			method: gameListQuery.RemoveURL,
			want:   "/lists/5/remove?order=asc&sort=title",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.method(tt.query); got != tt.want {
				t.Errorf("method(%+v) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

// TestSortGameList checks each sort in both orders. Games without a release date are last in both orders.
func TestSortGameList(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	t3 := t1.Add(2 * time.Hour)
	entry := func(igdbID int64, title string, releasedAt *time.Time, addedAt time.Time) database.GameListEntry {
		return database.GameListEntry{
			Game:    dbgen.Game{IgdbID: igdbID, Title: title, ReleasedAt: releasedAt},
			AddedAt: addedAt,
		}
	}
	entries := []database.GameListEntry{
		entry(1, "Alpha", new(time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)), t2),
		entry(2, "Beta", nil, t1),
		entry(3, "Gamma", new(time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)), t3),
	}

	tests := []struct {
		sort  gameListSort
		order sortOrder
		want  []int64
	}{
		{sort: gameListSortAdded, order: sortOrderDesc, want: []int64{3, 1, 2}},
		{sort: gameListSortAdded, order: sortOrderAsc, want: []int64{2, 1, 3}},
		{sort: gameListSortTitle, order: sortOrderAsc, want: []int64{1, 2, 3}},
		{sort: gameListSortTitle, order: sortOrderDesc, want: []int64{3, 2, 1}},
		{sort: gameListSortReleased, order: sortOrderAsc, want: []int64{3, 1, 2}},
		{sort: gameListSortReleased, order: sortOrderDesc, want: []int64{1, 3, 2}},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort)+" "+string(tt.order), func(t *testing.T) {
			sorted := sortGameList(slices.Clone(entries), tt.sort, tt.order)
			got := []int64{}
			for _, e := range sorted {
				got = append(got, e.Game.IgdbID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("sortGameList(%s, %s) = %v, want %v", tt.sort, tt.order, got, tt.want)
			}
		})
	}
}
