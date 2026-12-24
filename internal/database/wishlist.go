package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// WishlistEntry is one game on the wishlist of a user, with the date it was added.
type WishlistEntry struct {
	Game    dbgen.Game
	AddedAt time.Time
}

// ListWishlist returns the user's wishlist, sorted by release date with unreleased games last.
func (s *Store) ListWishlist(ctx context.Context, userID int64) ([]WishlistEntry, error) {
	rows, err := s.queries.ListWishlistedUserGames(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list wishlisted user games: %w", err)
	}

	entries := make([]WishlistEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, WishlistEntry{
			Game:    row.Game,
			AddedAt: row.UserGame.AddedAt,
		})
	}
	return entries, nil
}

// AddToWishlist adds a game to the user's wishlist, and caches game in the catalog (see saveCatalogGame). now is the
// fetch time of the game and the date of the new entry. A game that is already in the library or on the wishlist counts
// as success and keeps its entry. A repeated add saves the current data of the game.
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

		_, err = q.CreateWishlistedUserGame(ctx, dbgen.CreateWishlistedUserGameParams{
			UserID:  userID,
			GameID:  storedGame.ID,
			AddedAt: now,
		})
		if err != nil {
			return fmt.Errorf("create wishlisted user game: %w", err)
		}

		return nil
	})
}

// RemoveFromWishlist removes a game from the user's wishlist. A game that is not on the wishlist, or that is in the
// library, counts as success and is not changed. The game stays in the lists of the user.
func (s *Store) RemoveFromWishlist(ctx context.Context, userID, igdbID int64) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		entry, err := q.GetUserGameByIGDBID(ctx, dbgen.GetUserGameByIGDBIDParams{
			UserID: userID,
			IgdbID: igdbID,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("get user game by igdb id: %w", err)
		}

		if !entry.UserGame.Wishlisted {
			return nil
		}

		err = q.DeleteUserGame(ctx, entry.UserGame.ID)
		if err != nil {
			return fmt.Errorf("delete user game: %w", err)
		}

		return nil
	})
}
