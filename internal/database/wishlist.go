package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// ErrAlreadyAdded is returned when wishlisting a game that is already in the library or on the wishlist.
var ErrAlreadyAdded = errors.New("game is already in the library or wishlist")

// ListWishlist returns the user's wishlist, sorted by release date with unreleased games last.
func (s *Store) ListWishlist(ctx context.Context, userID int64) ([]dbgen.ListWishlistedUserGamesRow, error) {
	return s.queries.ListWishlistedUserGames(ctx, userID)
}

// AddToWishlist adds a game to the user's wishlist, and caches game in the catalog (see saveCatalogGame). now is the
// fetch time of the game and the date of the new entry. Returns ErrAlreadyAdded if the game is already in the library
// or on the wishlist.
func (s *Store) AddToWishlist(
	ctx context.Context,
	userID int64,
	game CatalogGame,
	now time.Time,
) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		storedGame, err := saveCatalogGame(ctx, q, game, now)
		if err != nil {
			return fmt.Errorf("save game: %w", err)
		}

		insertedRows, err := q.CreateWishlistedUserGame(ctx, dbgen.CreateWishlistedUserGameParams{
			UserID:  userID,
			GameID:  storedGame.ID,
			AddedAt: now,
		})
		if err != nil {
			return fmt.Errorf("create wishlisted user game: %w", err)
		}
		if insertedRows == 0 {
			return ErrAlreadyAdded
		}

		return nil
	})
}
