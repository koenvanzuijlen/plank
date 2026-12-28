package server

import (
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// TestSearchResultCan checks which add forms change something for each state of a game.
func TestSearchResultCan(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		state        database.UserGameState
		wantLibrary  bool
		wantWishlist bool
	}{
		{"neither", database.UserGameState{}, true, true},
		{"wishlist", database.UserGameState{Wishlisted: true}, true, false},
		{"library", database.UserGameState{InLibrary: true, Status: "backlog"}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := searchResult{State: tt.state}
			if got := result.CanAddToLibrary(); got != tt.wantLibrary {
				t.Errorf("CanAddToLibrary() = %v, want %v", got, tt.wantLibrary)
			}
			if got := result.CanAddToWishlist(); got != tt.wantWishlist {
				t.Errorf("CanAddToWishlist() = %v, want %v", got, tt.wantWishlist)
			}
		})
	}
}

// TestSearchResults checks that the results keep the order of the games, and that a game without a state gets the zero
// state.
func TestSearchResults(t *testing.T) {
	t.Parallel()
	games := []igdb.Game{{ID: 1942, Name: "A"}, {ID: 80, Name: "B"}}
	states := map[int64]database.UserGameState{1942: {InLibrary: true}}

	results := searchResults(games, states)
	if len(results) != 2 {
		t.Fatalf("len(searchResults()) = %d, want 2", len(results))
	}
	if results[0].Game.ID != 1942 || results[1].Game.ID != 80 {
		t.Errorf("searchResults() IDs = [%d %d], want [1942 80]", results[0].Game.ID, results[1].Game.ID)
	}
	if !results[0].State.InLibrary {
		t.Errorf("results[0].State.InLibrary = false, want true")
	}
	if results[1].State != (database.UserGameState{}) {
		t.Errorf("results[1].State = %v, want the zero state", results[1].State)
	}
}
