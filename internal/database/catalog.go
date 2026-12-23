package database

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// CatalogItem is a catalog record with only an IGDB ID and a name: a platform, a genre, a theme, a game mode, a
// company, a series or a franchise.
type CatalogItem struct {
	IGDBID int64
	Name   string
}

// CatalogGame is a game as the catalog caches it: the game, the platforms it is released on, its genres, themes and
// game modes, the companies that developed or published it, its series and franchises, and the release date of each
// platform. Every catalog write takes a CatalogGame, so a new kind of game data is one more field.
type CatalogGame struct {
	Game       dbgen.UpsertGameParams
	Platforms  []dbgen.UpsertPlatformParams
	Genres     []dbgen.UpsertGenreParams
	Themes     []dbgen.UpsertThemeParams
	GameModes  []dbgen.UpsertGameModeParams
	Companies  []CatalogCompany
	Series     []dbgen.UpsertSeriesParams
	Franchises []dbgen.UpsertFranchiseParams
	Releases   map[int64]PlatformRelease // key: platform IGDB ID; a platform without a key has no known release
}

// CatalogCompany is a company that worked on a catalog game, with its roles. At least one role is true.
type CatalogCompany struct {
	Company   dbgen.UpsertCompanyParams
	Developer bool
	Publisher bool
}

// PlatformRelease is the release of a catalog game on one platform. ReleasedAt and DateFormat are nil when the
// date is unknown. DateFormat is the IGDB precision of ReleasedAt, see igdb.DateFormatDay.
type PlatformRelease struct {
	ReleasedAt  *time.Time
	DateFormat  *string
	EarlyAccess bool
}

// SaveGame caches game in the catalog, in one transaction. Its catalog data replaces the stored data; the cached DLC
// list (dlcs_fetched_at) is kept.
func (s *Store) SaveGame(
	ctx context.Context,
	game CatalogGame,
) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		_, err := saveCatalogGame(ctx, q, game)
		if err != nil {
			return fmt.Errorf("save catalog game: %w", err)
		}
		return nil
	})
}

// saveCatalogGame upserts game.Game, replaces its platforms and the other catalog data of CatalogGame, and returns the
// stored game. It runs on q, so callers can use it inside a transaction.
func saveCatalogGame(
	ctx context.Context,
	q *dbgen.Queries,
	game CatalogGame,
) (dbgen.Game, error) {
	storedGame, err := q.UpsertGame(ctx, game.Game)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("upsert game: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Platforms, q.DeleteGamePlatforms, q.UpsertPlatform,
		func(platform dbgen.UpsertPlatformParams, storedPlatform dbgen.Platform) error {
			release := game.Releases[platform.IgdbID]
			return q.CreateGamePlatform(ctx, dbgen.CreateGamePlatformParams{
				GameID:            storedGame.ID,
				PlatformID:        storedPlatform.ID,
				ReleasedAt:        release.ReleasedAt,
				ReleaseDateFormat: release.DateFormat,
				EarlyAccess:       release.EarlyAccess,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game platforms: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Genres, q.DeleteGameGenres, q.UpsertGenre,
		func(_ dbgen.UpsertGenreParams, genre dbgen.Genre) error {
			return q.CreateGameGenre(ctx, dbgen.CreateGameGenreParams{
				GameID:  storedGame.ID,
				GenreID: genre.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game genres: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Themes, q.DeleteGameThemes, q.UpsertTheme,
		func(_ dbgen.UpsertThemeParams, theme dbgen.Theme) error {
			return q.CreateGameTheme(ctx, dbgen.CreateGameThemeParams{
				GameID:  storedGame.ID,
				ThemeID: theme.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game themes: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.GameModes, q.DeleteGameGameModes, q.UpsertGameMode,
		func(_ dbgen.UpsertGameModeParams, gameMode dbgen.GameMode) error {
			return q.CreateGameGameMode(ctx, dbgen.CreateGameGameModeParams{
				GameID:     storedGame.ID,
				GameModeID: gameMode.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game modes: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Companies, q.DeleteGameCompanies,
		func(ctx context.Context, company CatalogCompany) (dbgen.Company, error) {
			return q.UpsertCompany(ctx, dbgen.UpsertCompanyParams{
				IgdbID:    company.Company.IgdbID,
				Name:      company.Company.Name,
				FetchedAt: company.Company.FetchedAt,
			})
		},
		func(company CatalogCompany, storedCompany dbgen.Company) error {
			return q.CreateGameCompany(ctx, dbgen.CreateGameCompanyParams{
				GameID:    storedGame.ID,
				CompanyID: storedCompany.ID,
				Developer: company.Developer,
				Publisher: company.Publisher,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game companies: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Series, q.DeleteGameSeries, q.UpsertSeries,
		func(_ dbgen.UpsertSeriesParams, series dbgen.Series) error {
			return q.CreateGameSeries(ctx, dbgen.CreateGameSeriesParams{
				GameID:   storedGame.ID,
				SeriesID: series.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game series: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Franchises, q.DeleteGameFranchises, q.UpsertFranchise,
		func(_ dbgen.UpsertFranchiseParams, franchise dbgen.Franchise) error {
			return q.CreateGameFranchise(ctx, dbgen.CreateGameFranchiseParams{
				GameID:      storedGame.ID,
				FranchiseID: franchise.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game franchises: %w", err)
	}
	return storedGame, nil
}

// replaceGameLinks replaces the links between the game with the ID gameID and its catalog items of one kind, such as
// its genres. It calls deleteLinks, then saves each item of items with upsert and links the result with createLink.
func replaceGameLinks[P, R any](
	ctx context.Context,
	gameID int64,
	items []P,
	deleteLinks func(context.Context, int64) error,
	upsert func(context.Context, P) (R, error),
	createLink func(item P, stored R) error,
) error {
	err := deleteLinks(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete links: %w", err)
	}
	for i, item := range items {
		stored, err := upsert(ctx, item)
		if err != nil {
			return fmt.Errorf("upsert item %d: %w", i, err)
		}
		err = createLink(item, stored)
		if err != nil {
			return fmt.Errorf("link item %d: %w", i, err)
		}
	}
	return nil
}

// ListCatalogIGDBIDs returns the IGDB IDs of every game in the catalog, from low to high.
func (s *Store) ListCatalogIGDBIDs(ctx context.Context) ([]int64, error) {
	igdbIDs, err := s.queries.ListGamesIGDBIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list games igdb ids: %w", err)
	}
	return igdbIDs, nil
}

// DeleteUnusedGames deletes the games that nobody uses from the catalog, with their platform links, and returns how
// many it deleted. A game stays when a user has it in the library, on the wishlist or in a list, or owns it as DLC.
// The DLC of such a game, its base game and the other DLC of that base game also stay, so their pages stay complete.
func (s *Store) DeleteUnusedGames(ctx context.Context) (int64, error) {
	rows, err := s.queries.DeleteUnusedGames(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete unused games: %w", err)
	}
	return rows, nil
}
