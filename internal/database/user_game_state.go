package database

import (
	"context"
	"fmt"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// UserGameState is the relation of a user with one game. The zero value means that the game is neither in the
// library nor on the wishlist. Status and Rating are empty for a game that is not in the library or not rated.
type UserGameState struct {
	InLibrary  bool
	Wishlisted bool
	Status     GameStatus
	Rating     int64
}

// ListUserGameStates returns the state of each game with one of igdbIDs in the library and on the wishlist of the
// user, keyed by IGDB ID. A game that the user does not have is not in the map; its lookup gives the zero value.
func (s *Store) ListUserGameStates(ctx context.Context, userID int64, igdbIDs []int64) (map[int64]UserGameState, error) {
	rows, err := s.queries.ListUserGamesByIGDBIDs(ctx, dbgen.ListUserGamesByIGDBIDsParams{
		UserID:  userID,
		IgdbIds: igdbIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("list user games by igdb ids: %w", err)
	}

	result := make(map[int64]UserGameState, len(rows))
	for _, row := range rows {
		result[row.IgdbID] = UserGameState{
			InLibrary:  !row.Wishlisted,
			Wishlisted: row.Wishlisted,
			Status:     gameStatusFrom(row.Status),
			Rating:     ratingFrom(row.Rating),
		}
	}

	return result, nil
}

// ratingFrom converts the nullable rating column to a rating. A nil rating becomes 0, which means not rated.
func ratingFrom(rating *int64) int64 {
	if rating != nil {
		return *rating
	}
	return 0
}
