package database

import (
	"context"
	"fmt"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// CatalogItems holds the full IGDB lists of genres, themes, game modes and platforms, as SaveCatalogItems saves them.
type CatalogItems struct {
	Genres    []dbgen.UpsertGenreParams
	Themes    []dbgen.UpsertThemeParams
	GameModes []dbgen.UpsertGameModeParams
	Platforms []dbgen.UpsertPlatformParams
}

// SaveCatalogItems upserts every item of items in the catalog, in one transaction. An item that exists gets the new
// name and fetch time, and keeps its links to games. Items that items leaves out stay in the catalog. Returns an error
// if an item can't be saved; then nothing is saved.
func (s *Store) SaveCatalogItems(ctx context.Context, items CatalogItems) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		if err := upsertEach(ctx, items.Genres, q.UpsertGenre); err != nil {
			return fmt.Errorf("upsert genres: %w", err)
		}
		if err := upsertEach(ctx, items.Themes, q.UpsertTheme); err != nil {
			return fmt.Errorf("upsert themes: %w", err)
		}
		if err := upsertEach(ctx, items.GameModes, q.UpsertGameMode); err != nil {
			return fmt.Errorf("upsert game modes: %w", err)
		}
		if err := upsertEach(ctx, items.Platforms, q.UpsertPlatform); err != nil {
			return fmt.Errorf("upsert platforms: %w", err)
		}
		return nil
	})
}

// upsertEach calls upsert for each item of items, in order, and ignores the returned rows. Returns the first error,
// with the position of the item.
func upsertEach[P, R any](ctx context.Context, items []P, upsert func(context.Context, P) (R, error)) error {
	for i, item := range items {
		if _, err := upsert(ctx, item); err != nil {
			return fmt.Errorf("item %d: %w", i, err)
		}
	}
	return nil
}

// ListGenres returns every genre in the catalog, by name.
func (s *Store) ListGenres(ctx context.Context) ([]dbgen.Genre, error) {
	genres, err := s.queries.ListGenres(ctx)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}
	return genres, nil
}
