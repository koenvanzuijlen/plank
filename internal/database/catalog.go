package database

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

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
	err = saveGamePlatforms(ctx, q, storedGame.ID, game.Platforms, game.Releases)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game platforms: %w", err)
	}
	err = saveGameGenres(ctx, q, storedGame.ID, game.Genres)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game genres: %w", err)
	}
	err = saveGameThemes(ctx, q, storedGame.ID, game.Themes)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game themes: %w", err)
	}
	err = saveGameModes(ctx, q, storedGame.ID, game.GameModes)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game modes: %w", err)
	}
	err = saveGameCompanies(ctx, q, storedGame.ID, game.Companies)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game companies: %w", err)
	}
	err = saveGameSeries(ctx, q, storedGame.ID, game.Series)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game series: %w", err)
	}
	err = saveGameFranchises(ctx, q, storedGame.ID, game.Franchises)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game franchises: %w", err)
	}
	return storedGame, nil
}

// saveGamePlatforms replaces the platforms of the game with the ID gameID in game_platforms with platforms, each with
// its release from releases, and upserts each platform.
func saveGamePlatforms(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	platforms []dbgen.UpsertPlatformParams,
	releases map[int64]PlatformRelease,
) error {
	err := q.DeleteGamePlatforms(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game platform: %w", err)
	}
	for _, platform := range platforms {
		storedPlatform, err := q.UpsertPlatform(ctx, platform)
		if err != nil {
			return fmt.Errorf("upsert platform: %w", err)
		}
		release := releases[platform.IgdbID]
		err = q.CreateGamePlatform(ctx, dbgen.CreateGamePlatformParams{
			GameID:            gameID,
			PlatformID:        storedPlatform.ID,
			ReleasedAt:        release.ReleasedAt,
			ReleaseDateFormat: release.DateFormat,
			EarlyAccess:       release.EarlyAccess,
		})
		if err != nil {
			return fmt.Errorf("create game platform: %w", err)
		}
	}
	return nil
}

// saveGameGenres replaces the genres of the game with the ID gameID in game_genres with genres, and upserts each genre.
func saveGameGenres(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	genres []dbgen.UpsertGenreParams,
) error {
	err := q.DeleteGameGenres(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game genres: %w", err)
	}
	for _, genre := range genres {
		storedGenre, err := q.UpsertGenre(ctx, genre)
		if err != nil {
			return fmt.Errorf("upsert genre: %w", err)
		}
		err = q.CreateGameGenre(ctx, dbgen.CreateGameGenreParams{
			GameID:  gameID,
			GenreID: storedGenre.ID,
		})
		if err != nil {
			return fmt.Errorf("create game genre: %w", err)
		}
	}
	return nil
}

// saveGameThemes replaces the themes of the game with the ID gameID in game_themes with themes, and upserts each theme.
func saveGameThemes(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	themes []dbgen.UpsertThemeParams,
) error {
	err := q.DeleteGameThemes(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game themes: %w", err)
	}
	for _, theme := range themes {
		storedTheme, err := q.UpsertTheme(ctx, theme)
		if err != nil {
			return fmt.Errorf("upsert theme: %w", err)
		}
		err = q.CreateGameTheme(ctx, dbgen.CreateGameThemeParams{
			GameID:  gameID,
			ThemeID: storedTheme.ID,
		})
		if err != nil {
			return fmt.Errorf("create game theme: %w", err)
		}
	}
	return nil
}

// saveGameModes replaces the game modes of the game with the ID gameID in game_game_modes with modes, and upserts each
// game mode.
func saveGameModes(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	modes []dbgen.UpsertGameModeParams,
) error {
	err := q.DeleteGameGameModes(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game game modes: %w", err)
	}
	for _, mode := range modes {
		storedMode, err := q.UpsertGameMode(ctx, mode)
		if err != nil {
			return fmt.Errorf("upsert game mode: %w", err)
		}
		err = q.CreateGameGameMode(ctx, dbgen.CreateGameGameModeParams{
			GameID:     gameID,
			GameModeID: storedMode.ID,
		})
		if err != nil {
			return fmt.Errorf("create game game mode: %w", err)
		}
	}
	return nil
}

// saveGameCompanies replaces the companies of the game with the ID gameID in game_companies with companies, and upserts
// each company. Each company appears once in companies.
func saveGameCompanies(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	companies []CatalogCompany,
) error {
	err := q.DeleteGameCompanies(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game companies: %w", err)
	}
	for _, company := range companies {
		storedCompany, err := q.UpsertCompany(ctx, company.Company)
		if err != nil {
			return fmt.Errorf("upsert company: %w", err)
		}
		err = q.CreateGameCompany(ctx, dbgen.CreateGameCompanyParams{
			GameID:    gameID,
			CompanyID: storedCompany.ID,
			Developer: company.Developer,
			Publisher: company.Publisher,
		})
		if err != nil {
			return fmt.Errorf("create game company: %w", err)
		}
	}
	return nil
}

// saveGameSeries replaces the series of the game with the ID gameID in game_series with series, and upserts each
// series.
func saveGameSeries(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	series []dbgen.UpsertSeriesParams,
) error {
	err := q.DeleteGameSeries(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game series: %w", err)
	}
	for _, s := range series {
		storedSeries, err := q.UpsertSeries(ctx, s)
		if err != nil {
			return fmt.Errorf("upsert series: %w", err)
		}
		err = q.CreateGameSeries(ctx, dbgen.CreateGameSeriesParams{
			GameID:   gameID,
			SeriesID: storedSeries.ID,
		})
		if err != nil {
			return fmt.Errorf("create game series: %w", err)
		}
	}
	return nil
}

// saveGameFranchises replaces the franchises of the game with the ID gameID in game_franchises with franchises, and
// upserts each franchise.
func saveGameFranchises(
	ctx context.Context,
	q *dbgen.Queries,
	gameID int64,
	franchises []dbgen.UpsertFranchiseParams,
) error {
	err := q.DeleteGameFranchises(ctx, gameID)
	if err != nil {
		return fmt.Errorf("delete game franchises: %w", err)
	}
	for _, f := range franchises {
		storedFranchise, err := q.UpsertFranchise(ctx, f)
		if err != nil {
			return fmt.Errorf("upsert franchise: %w", err)
		}
		err = q.CreateGameFranchise(ctx, dbgen.CreateGameFranchiseParams{
			GameID:      gameID,
			FranchiseID: storedFranchise.ID,
		})
		if err != nil {
			return fmt.Errorf("create game franchise: %w", err)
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
