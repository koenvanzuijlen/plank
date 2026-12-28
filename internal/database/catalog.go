package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// ErrPlatformNotFound is returned when a platform isn't in the catalog.
var ErrPlatformNotFound = errors.New("platform not found")

// ErrPlatformNotForGame is returned when adding a copy on a platform the game isn't released on.
var ErrPlatformNotForGame = errors.New("game not available on this platform")

// CatalogItem is a catalog record with only an IGDB ID and a name: a platform, a genre, a theme, a game mode, a
// company, a series or a franchise.
type CatalogItem struct {
	IGDBID int64
	Name   string
}

// CatalogGame is a game as the catalog caches it, with its platforms and their releases, its genres, themes and game
// modes, the companies that developed or published it, and its series and franchises. Every catalog write takes a
// CatalogGame, so a new kind of game data is one more field.
type CatalogGame struct {
	IGDBID       int64
	ParentIGDBID *int64 // nil when IGDB has no parent game
	Title        string
	GameType     igdb.GameType
	CoverURL     *string
	ReleasedAt   *time.Time // the first release on any platform
	Summary      *string
	Platforms    []CatalogPlatform
	Genres       []CatalogItem
	Themes       []CatalogItem
	GameModes    []CatalogItem
	Companies    []CatalogCompany
	Series       []CatalogItem
	Franchises   []CatalogItem
}

// CatalogPlatform is a platform of a catalog game, with the release of the game on it. The zero Release means that
// the release is unknown.
type CatalogPlatform struct {
	CatalogItem
	Release PlatformRelease
}

// CatalogCompany is a company that worked on a catalog game, with its roles. At least one role is true.
type CatalogCompany struct {
	CatalogItem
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

// SaveGame caches game in the catalog, in one transaction. The game is saved as fetched at fetchedAt. Its catalog data
// replaces the stored data; the cached DLC list (dlcs_fetched_at) is kept.
func (s *Store) SaveGame(
	ctx context.Context,
	game CatalogGame,
	fetchedAt time.Time,
) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		_, err := saveCatalogGame(ctx, q, game, fetchedAt)
		if err != nil {
			return fmt.Errorf("save catalog game: %w", err)
		}
		return nil
	})
}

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

// ListGenres returns every genre in the catalog, by name.
func (s *Store) ListGenres(ctx context.Context) ([]dbgen.Genre, error) {
	genres, err := s.queries.ListGenres(ctx)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}
	return genres, nil
}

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

// saveCatalogGame upserts game, replaces its platforms and its other catalog data, and returns the stored game. The
// game and its catalog items are saved as fetched at fetchedAt. It runs on q, so callers can use it inside a
// transaction.
func saveCatalogGame(
	ctx context.Context,
	q *dbgen.Queries,
	game CatalogGame,
	fetchedAt time.Time,
) (dbgen.Game, error) {
	storedGame, err := q.UpsertGame(ctx, dbgen.UpsertGameParams{
		IgdbID:       game.IGDBID,
		FetchedAt:    fetchedAt,
		ParentIgdbID: game.ParentIGDBID,
		Title:        game.Title,
		GameType:     int64(game.GameType),
		CoverUrl:     game.CoverURL,
		ReleasedAt:   game.ReleasedAt,
		Summary:      game.Summary,
	})
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("upsert game: %w", err)
	}

	savePlatform := upsertItem(q.UpsertPlatform, fetchedAt)
	err = replaceGameLinks(ctx, storedGame.ID, game.Platforms, q.DeleteGamePlatforms,
		func(ctx context.Context, platform CatalogPlatform) (dbgen.Platform, error) {
			return savePlatform(ctx, platform.CatalogItem)
		},
		func(platform CatalogPlatform, storedPlatform dbgen.Platform) error {
			return q.CreateGamePlatform(ctx, dbgen.CreateGamePlatformParams{
				GameID:            storedGame.ID,
				PlatformID:        storedPlatform.ID,
				ReleasedAt:        platform.Release.ReleasedAt,
				ReleaseDateFormat: platform.Release.DateFormat,
				EarlyAccess:       platform.Release.EarlyAccess,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game platforms: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Genres, q.DeleteGameGenres, upsertItem(q.UpsertGenre, fetchedAt),
		func(_ CatalogItem, genre dbgen.Genre) error {
			return q.CreateGameGenre(ctx, dbgen.CreateGameGenreParams{
				GameID:  storedGame.ID,
				GenreID: genre.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game genres: %w", err)
	}

	err = replaceGameLinks(ctx, storedGame.ID, game.Themes, q.DeleteGameThemes, upsertItem(q.UpsertTheme, fetchedAt),
		func(_ CatalogItem, theme dbgen.Theme) error {
			return q.CreateGameTheme(ctx, dbgen.CreateGameThemeParams{
				GameID:  storedGame.ID,
				ThemeID: theme.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game themes: %w", err)
	}

	err = replaceGameLinks(
		ctx,
		storedGame.ID,
		game.GameModes,
		q.DeleteGameGameModes,
		upsertItem(q.UpsertGameMode, fetchedAt),
		func(_ CatalogItem, gameMode dbgen.GameMode) error {
			return q.CreateGameGameMode(ctx, dbgen.CreateGameGameModeParams{
				GameID:     storedGame.ID,
				GameModeID: gameMode.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game modes: %w", err)
	}

	saveCompany := upsertItem(q.UpsertCompany, fetchedAt)
	err = replaceGameLinks(ctx, storedGame.ID, game.Companies, q.DeleteGameCompanies,
		func(ctx context.Context, company CatalogCompany) (dbgen.Company, error) {
			return saveCompany(ctx, company.CatalogItem)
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

	err = replaceGameLinks(ctx, storedGame.ID, game.Series, q.DeleteGameSeries, upsertItem(q.UpsertSeries, fetchedAt),
		func(_ CatalogItem, series dbgen.Series) error {
			return q.CreateGameSeries(ctx, dbgen.CreateGameSeriesParams{
				GameID:   storedGame.ID,
				SeriesID: series.ID,
			})
		},
	)
	if err != nil {
		return dbgen.Game{}, fmt.Errorf("save game series: %w", err)
	}

	err = replaceGameLinks(
		ctx,
		storedGame.ID,
		game.Franchises,
		q.DeleteGameFranchises,
		upsertItem(q.UpsertFranchise, fetchedAt),
		func(_ CatalogItem, franchise dbgen.Franchise) error {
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

// platformIDFor returns the internal ID of the platform with the given IGDB ID, or nil if platformIGDBID is nil.
// Returns ErrPlatformNotFound if the platform isn't in the catalog.
func platformIDFor(ctx context.Context, q *dbgen.Queries, platformIGDBID *int64) (*int64, error) {
	if platformIGDBID == nil {
		return nil, nil
	}

	platform, err := q.GetPlatformByIGDBID(ctx, *platformIGDBID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPlatformNotFound
		}
		return nil, fmt.Errorf("get platform by igdb id: %w", err)
	}
	return &platform.ID, nil
}
