package database

import (
	"context"
	"fmt"
)

// ListGameIDsWithGenre returns the internal IDs of the catalog games with the genre with the given IGDB ID, as a set.
// An unknown genre gives an empty set.
func (s *Store) ListGameIDsWithGenre(ctx context.Context, genreIGDBID int64) (map[int64]bool, error) {
	ids, err := s.queries.ListGameIDsByGenreIGDBID(ctx, genreIGDBID)
	if err != nil {
		return nil, fmt.Errorf("list game ids by genre igdb id: %w", err)
	}

	result := make(map[int64]bool, len(ids))
	for _, id := range ids {
		result[id] = true
	}

	return result, nil
}

// ListGenresOfGames returns the genre names of each game in gameIDs, by internal game ID, each list sorted by name. A
// game without genres is not in the map.
func (s *Store) ListGenresOfGames(ctx context.Context, gameIDs []int64) (map[int64][]string, error) {
	if len(gameIDs) == 0 {
		return make(map[int64][]string), nil
	}

	rows, err := s.queries.ListGenreNamesForGameIDs(ctx, gameIDs)
	if err != nil {
		return nil, fmt.Errorf("list genre names for game ids: %w", err)
	}

	result := make(map[int64][]string, len(gameIDs))
	for _, row := range rows {
		result[row.GameID] = append(result[row.GameID], row.Name)
	}

	return result, nil
}
