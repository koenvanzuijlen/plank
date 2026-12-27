package server

import "testing"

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
