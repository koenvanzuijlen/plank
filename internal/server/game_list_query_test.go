package server

import (
	"net/url"
	"testing"
)

// TestParseGameListQuery checks the defaults of the list page query, select mode, and that unknown values are
// rejected.
func TestParseGameListQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query         string
		wantOK        bool
		wantSort      sortSelection
		wantSelecting bool
	}{
		{query: "", wantOK: true, wantSort: sortSelection{"added", "desc"}, wantSelecting: false},
		{query: "sort=title", wantOK: true, wantSort: sortSelection{"title", "asc"}, wantSelecting: false},
		{query: "sort=released&order=desc", wantOK: true, wantSort: sortSelection{"released", "desc"}, wantSelecting: false},
		{query: "sort=bogus", wantOK: false},
		{query: "order=bogus", wantOK: false},
		{query: "select=true", wantOK: true, wantSort: sortSelection{"added", "desc"}, wantSelecting: true},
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
			want := gameListQuery{ListID: 5, Sort: tt.wantSort, Selecting: tt.wantSelecting}
			if got != want {
				t.Errorf("parseGameListQuery(%q) = %+v, want %+v", tt.query, got, want)
			}
		})
	}
}

// TestGameListQueryURL checks the URLs that a list page query builds, in and outside select mode.
func TestGameListQueryURL(t *testing.T) {
	t.Parallel()
	added := sortSelection{Field: "added", Order: sortOrderDesc}
	title := sortSelection{Field: "title", Order: sortOrderAsc}
	tests := []struct {
		name   string
		query  gameListQuery
		method func(gameListQuery) string
		want   string
	}{
		{
			name:   "URL",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: false},
			method: gameListQuery.URL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "URL in select mode",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
			method: gameListQuery.URL,
			want:   "/lists/5?order=asc&select=true&sort=title",
		},
		{
			name:   "order toggle",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: false},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&sort=title",
		},
		{
			name:   "order toggle in select mode",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=title",
		},
		{
			name:   "select on",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: false},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=added",
		},
		{
			name:   "select off",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: true},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "remove",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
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
