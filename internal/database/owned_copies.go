package database

import (
	"context"
	"fmt"
	"slices"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// AddOwnedCopy adds the user's copy of a library game on the given platform. The platform must be one the game is
// released on, according to the catalog. Returns ErrUserGameNotFound if the game isn't in the library,
// ErrPlatformNotFound if the platform isn't in the catalog, or ErrPlatformNotForGame if the game isn't released on it.
// A copy that exists counts as success.
func (s *Store) AddOwnedCopy(ctx context.Context, userID, igdbID, platformIGDBID int64) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		userGame, err := getLibraryUserGame(ctx, q, userID, igdbID)
		if err != nil {
			return fmt.Errorf("get library user game: %w", err)
		}

		platformID, err := platformIDFor(ctx, q, &platformIGDBID)
		if err != nil {
			return fmt.Errorf("get platform ID: %w", err)
		}

		platforms, err := q.ListPlatformsForGame(ctx, userGame.GameID)
		if err != nil {
			return fmt.Errorf("list platforms for game: %w", err)
		}

		if !slices.ContainsFunc(platforms, func(p dbgen.Platform) bool { return p.ID == *platformID }) {
			return ErrPlatformNotForGame
		}

		return createOwnedCopy(ctx, q, userGame.ID, *platformID)
	})
}

// RemoveOwnedCopy removes the user's copy of a game on the given platform, together with the DLC ownership on that
// copy. The library entry and its playthroughs stay, also when it was the last copy. A copy that does not exist counts
// as success. Returns ErrUserGameNotFound if the game isn't in the library.
func (s *Store) RemoveOwnedCopy(ctx context.Context, userID, igdbID, platformIGDBID int64) error {
	userGame, err := getLibraryUserGame(ctx, s.queries, userID, igdbID)
	if err != nil {
		return fmt.Errorf("get library user game: %w", err)
	}

	_, err = s.queries.DeleteOwnedCopy(ctx, dbgen.DeleteOwnedCopyParams{
		UserGameID: userGame.ID,
		IgdbID:     platformIGDBID,
	})
	if err != nil {
		return fmt.Errorf("delete owned copy: %w", err)
	}
	return nil
}

// createOwnedCopy adds a copy of the user game with the ID userGameID on the platform with the internal ID
// platformID. A copy that exists counts as success.
func createOwnedCopy(ctx context.Context, q *dbgen.Queries, userGameID, platformID int64) error {
	_, err := q.CreateOwnedCopy(ctx, dbgen.CreateOwnedCopyParams{
		UserGameID: userGameID,
		PlatformID: platformID,
	})
	if isUniqueViolation(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create owned copy: %w", err)
	}
	return nil
}
