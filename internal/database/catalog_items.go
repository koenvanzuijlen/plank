package database

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// CatalogItems holds the full IGDB lists of genres, themes, game modes and platforms, as SaveCatalogItems saves them.
type CatalogItems struct {
	Genres    []CatalogItem
	Themes    []CatalogItem
	GameModes []CatalogItem
	Platforms []CatalogItem
}

// SaveCatalogItems upserts every item of items in the catalog, in one transaction. Every item is saved as fetched at
// fetchedAt. An item that exists gets the new name and fetch time, and keeps its links to games. Items that items
// leaves out stay in the catalog. Returns an error if an item can't be saved; then nothing is saved.
func (s *Store) SaveCatalogItems(ctx context.Context, items CatalogItems, fetchedAt time.Time) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		if err := upsertEach(ctx, items.Genres, upsertItem(q.UpsertGenre, fetchedAt)); err != nil {
			return fmt.Errorf("upsert genres: %w", err)
		}
		if err := upsertEach(ctx, items.Themes, upsertItem(q.UpsertTheme, fetchedAt)); err != nil {
			return fmt.Errorf("upsert themes: %w", err)
		}
		if err := upsertEach(ctx, items.GameModes, upsertItem(q.UpsertGameMode, fetchedAt)); err != nil {
			return fmt.Errorf("upsert game modes: %w", err)
		}
		if err := upsertEach(ctx, items.Platforms, upsertItem(q.UpsertPlatform, fetchedAt)); err != nil {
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

// catalogItemParams is the type set of the sqlc parameters that upsert a catalog item, such as
// dbgen.UpsertPlatformParams. sqlc generates one struct per table, and these structs have the same fields.
type catalogItemParams interface {
	~struct {
		IgdbID    int64
		FetchedAt time.Time
		Name      string
	}
}

// upsertItem returns a function that saves a catalog item with upsert, the query of its table, as fetched at
// fetchedAt.
func upsertItem[P catalogItemParams, R any](
	upsert func(context.Context, P) (R, error),
	fetchedAt time.Time,
) func(context.Context, CatalogItem) (R, error) {
	return func(ctx context.Context, item CatalogItem) (R, error) {
		value := P{
			IgdbID:    item.IGDBID,
			FetchedAt: fetchedAt,
			Name:      item.Name,
		}
		return upsert(ctx, value)
	}
}

// ListGenres returns every genre in the catalog, by name.
func (s *Store) ListGenres(ctx context.Context) ([]dbgen.Genre, error) {
	genres, err := s.queries.ListGenres(ctx)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}
	return genres, nil
}
