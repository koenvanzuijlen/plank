package server

import (
	"net/url"
	"testing"
)

// TestParseWishlistQuery checks the defaults of the wishlist query, and that unknown values are rejected.
func TestParseWishlistQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   wishlistQuery
		wantOK bool
	}{
		{query: "", want: wishlistQuery{Genre: 0, Sort: sortSelection{"released", "asc"}}, wantOK: true},
		{
			query:  "genre=12&sort=title&order=desc",
			want:   wishlistQuery{Genre: 12, Sort: sortSelection{"title", "desc"}},
			wantOK: true,
		},
		{query: "genre=abc"},
		{query: "sort=bogus"},
		{query: "order=bogus"},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := parseWishlistQuery(values)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("parseWishlistQuery(%q) = %+v, %v, want %+v, %v", tt.query, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestWishlistQueryURL(t *testing.T) {
	t.Parallel()
	released := sortSelection{Field: "released", Order: sortOrderAsc}
	tests := []struct {
		name  string
		query wishlistQuery
		want  string
	}{
		{"genre", wishlistQuery{Genre: 12, Sort: released}, "/wishlist?genre=12&order=asc&sort=released"},
		{"no genre", wishlistQuery{Sort: released}, "/wishlist?order=asc&sort=released"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.URL(); got != tt.want {
				t.Errorf("URL() = %q, want %q", got, tt.want)
			}
		})
	}
}
