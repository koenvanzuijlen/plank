package server

import (
	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// searchResult is one result of the search page: the game from IGDB and the state of the game for the user.
type searchResult struct {
	Game  igdb.Game
	State database.UserGameState
}

// searchResults combines the IGDB games of a search page with their state from states, in the same order.
func searchResults(games []igdb.Game, states map[int64]database.UserGameState) []searchResult {
	result := make([]searchResult, len(games))
	for i, game := range games {
		result[i] = searchResult{
			Game:  game,
			State: states[game.ID],
		}
	}
	return result
}

// CanAddToLibrary reports whether "Add to library" changes something: the game is not in the library yet.
func (r searchResult) CanAddToLibrary() bool {
	return !r.State.InLibrary
}

// CanAddToWishlist reports whether "Add to wishlist" changes something: the game is neither in the library nor on the
// wishlist.
func (r searchResult) CanAddToWishlist() bool {
	return !r.State.InLibrary && !r.State.Wishlisted
}
