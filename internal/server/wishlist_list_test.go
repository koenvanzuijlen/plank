package server

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// wishlistEntryBuilder returns a function that builds wishlist entries with IGDB IDs counting up from 1.
// A nil added gives the zero time.
func wishlistEntryBuilder() func(title string, released, added *time.Time) database.WishlistEntry {
	var nextID int64
	return func(title string, released, added *time.Time) database.WishlistEntry {
		nextID++
		entry := database.WishlistEntry{
			Game: dbgen.Game{Title: title, IgdbID: nextID, ReleasedAt: released},
		}
		if added != nil {
			entry.AddedAt = *added
		}
		return entry
	}
}

func TestWishlistQueryURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query wishlistQuery
		want  string
	}{
		{"genre", wishlistQuery{Genre: 12, Sort: wishlistSortReleased, Order: sortOrderAsc}, "/wishlist?genre=12&order=asc&sort=released"},
		{"no genre", wishlistQuery{Sort: wishlistSortReleased, Order: sortOrderAsc}, "/wishlist?order=asc&sort=released"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.URL(); got != tt.want {
				t.Errorf("URL() = %q, want %q", got, tt.want)
			}
		})
	}
}

// wishlistTitles returns the titles of entries in order.
func wishlistTitles(entries []database.WishlistEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Game.Title)
	}
	return out
}

func TestSortWishlist(t *testing.T) {
	t.Parallel()
	released := func() []database.WishlistEntry {
		e := wishlistEntryBuilder()
		return []database.WishlistEntry{
			e("B", day(time.March, 1), nil),
			e("A", nil, nil),
			e("C", day(time.January, 1), nil),
		}
	}
	added := func() []database.WishlistEntry {
		e := wishlistEntryBuilder()
		return []database.WishlistEntry{
			e("C", nil, day(time.January, 1)),
			e("B", nil, day(time.March, 1)),
			e("A", nil, day(time.March, 1)),
			e("D", nil, day(time.February, 1)),
		}
	}

	tests := []struct {
		name  string
		sort  wishlistSort
		order sortOrder
		games []database.WishlistEntry
		want  []string
	}{
		{
			name:  "released oldest first, unreleased last",
			sort:  wishlistSortReleased,
			order: sortOrderAsc,
			games: released(),
			want:  []string{"C", "B", "A"},
		},
		{
			name:  "released newest first, unreleased last",
			sort:  wishlistSortReleased,
			order: sortOrderDesc,
			games: released(),
			want:  []string{"B", "C", "A"},
		},
		{
			name:  "same release date ties by title",
			sort:  wishlistSortReleased,
			order: sortOrderAsc,
			games: func() []database.WishlistEntry {
				e := wishlistEntryBuilder()
				return []database.WishlistEntry{
					e("B", day(time.February, 1), nil),
					e("A", day(time.February, 1), nil),
				}
			}(),
			want: []string{"A", "B"},
		},
		{
			name:  "added newest first, ties by title",
			sort:  wishlistSortAdded,
			order: sortOrderDesc,
			games: added(),
			want:  []string{"A", "B", "D", "C"},
		},
		{
			name:  "added oldest first",
			sort:  wishlistSortAdded,
			order: sortOrderAsc,
			games: added(),
			want:  []string{"C", "D", "A", "B"},
		},
		{
			name:  "title descending",
			sort:  wishlistSortTitle,
			order: sortOrderDesc,
			games: func() []database.WishlistEntry {
				e := wishlistEntryBuilder()
				return []database.WishlistEntry{
					e("C", nil, nil),
					e("A", nil, nil),
					e("D", nil, nil),
					e("B", nil, nil),
				}
			}(),
			want: []string{"D", "C", "B", "A"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wishlistTitles(sortWishlist(tt.games, tt.sort, tt.order))
			if !slices.Equal(got, tt.want) {
				t.Errorf("sortWishlist(%q, %q) = %v, want %v", tt.sort, tt.order, got, tt.want)
			}
		})
	}
}
