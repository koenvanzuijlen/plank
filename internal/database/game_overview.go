package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// ErrGameNotInCatalog is returned when a game isn't in the catalog: it hasn't been fetched from IGDB yet.
var ErrGameNotInCatalog = errors.New("game not in the catalog")

// GameRelease is the release of a game on the platform with the name PlatformName.
type GameRelease struct {
	PlatformName string
	PlatformRelease
}

// GameCatalogData is the data of a game that comes from IGDB. Platforms are the platforms the game is released on.
// Releases are the release dates per platform, earliest first, with unknown dates last. Genres, Themes, GameModes,
// Series and Franchises are sorted by name. Developers and Publishers are the companies with that role, sorted by
// name. One company can be in both.
type GameCatalogData struct {
	Platforms  []dbgen.Platform
	Releases   []GameRelease
	Genres     []dbgen.Genre
	Themes     []dbgen.Theme
	GameModes  []dbgen.GameMode
	Developers []dbgen.Company
	Publishers []dbgen.Company
	Series     []dbgen.Series
	Franchises []dbgen.Franchise
}

// GameOverview is a catalog game with everything the game page shows. InLibrary and Wishlisted tell where the user has
// the game. Both are false for a game in neither. Status, Rating and Notes are empty for a game outside the library,
// and Rating is 0 for a game without a rating. OwnedPlatforms are the platforms of the user's copies (for DLC: the base
// game's copies it is owned on). DLCs and Parent come from the catalog; DLCs are sorted newest first, with undated DLC
// last. Parent is nil for a DLC whose base game isn't in the catalog, or that has no base game in IGDB. ParentInLibrary
// reports whether that base game is in the user's library (not on the wishlist). CopyDLCs lists, per owned copy, the
// DLC released on its platform. CopyDLCs and Playthroughs are empty for a game in neither place.
type GameOverview struct {
	Game dbgen.Game
	GameCatalogData
	InLibrary       bool // the game is in the library, and not on the wishlist
	Wishlisted      bool
	Status          GameStatus
	Rating          int64
	Notes           string
	OwnedPlatforms  []dbgen.Platform
	DLCs            []GameDLC
	Parent          *dbgen.Game
	ParentInLibrary bool
	CopyDLCs        map[int64][]CopyDLC // key: platform IGDB ID
	Playthroughs    []PlaythroughEntry
}

// IsDLC reports whether the game is a DLC, also when its base game is not in the catalog.
func (o GameOverview) IsDLC() bool {
	return igdb.GameType(o.Game.GameType).DLC()
}

// GetGame returns the overview of the catalog game with the given IGDB ID for the user. The game can be in the library,
// on the wishlist, or in neither. Returns ErrGameNotInCatalog if the game isn't in the catalog.
func (s *Store) GetGame(ctx context.Context, userID, igdbID int64) (GameOverview, error) {
	game, err := s.queries.GetGameByIGDBID(ctx, igdbID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GameOverview{}, ErrGameNotInCatalog
		}
		return GameOverview{}, fmt.Errorf("get game by igdb id: %w", err)
	}

	catalogData, err := s.gameCatalogData(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("get catalog data: %w", err)
	}

	userGame, err := s.findUserGame(ctx, userID, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("find user game: %w", err)
	}

	overview := GameOverview{
		Game:            game,
		GameCatalogData: catalogData,
		CopyDLCs:        make(map[int64][]CopyDLC),
	}

	if overview.IsDLC() {
		err = s.addDLCData(ctx, userID, &overview)
	} else {
		err = s.addBaseGameData(ctx, userID, userGame, &overview)
	}
	if err != nil {
		return GameOverview{}, fmt.Errorf("add game data: %w", err)
	}

	if userGame != nil {
		overview.InLibrary = !userGame.Wishlisted
		overview.Wishlisted = userGame.Wishlisted
		overview.Status = gameStatusFrom(userGame.Status)
		overview.Rating = ratingFrom(userGame.Rating)
		if userGame.Notes != nil {
			overview.Notes = *userGame.Notes
		}

		playthroughRows, err := s.queries.ListPlaythroughsForUserGameID(ctx, userGame.ID)
		if err != nil {
			return GameOverview{}, fmt.Errorf("list playthroughs: %w", err)
		}
		overview.Playthroughs = make([]PlaythroughEntry, 0, len(playthroughRows))
		for _, row := range playthroughRows {
			overview.Playthroughs = append(overview.Playthroughs, PlaythroughEntry(row))
		}
	}

	return overview, nil
}

// gameCatalogData returns the catalog data of the game with the internal ID gameID. Returns an error if a query fails.
func (s *Store) gameCatalogData(ctx context.Context, gameID int64) (GameCatalogData, error) {
	platforms, err := s.queries.ListPlatformsForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list platforms for game: %w", err)
	}

	releaseRows, err := s.queries.ListPlatformReleasesForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list platform releases for game: %w", err)
	}
	releases := make([]GameRelease, 0, len(releaseRows))
	for _, row := range releaseRows {
		releases = append(releases, GameRelease{
			PlatformName: row.Name,
			ReleasedAt:   row.ReleasedAt,
			DateFormat:   row.ReleaseDateFormat,
			EarlyAccess:  row.EarlyAccess,
		})
	}

	genres, err := s.queries.ListGenresForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list genres for game: %w", err)
	}

	themes, err := s.queries.ListThemesForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list themes for game: %w", err)
	}

	gameModes, err := s.queries.ListGameModesForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list game modes for game: %w", err)
	}

	developers, err := s.queries.ListDevelopersForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list developers for game: %w", err)
	}

	publishers, err := s.queries.ListPublishersForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list publishers for game: %w", err)
	}

	series, err := s.queries.ListSeriesForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list series for game: %w", err)
	}

	franchises, err := s.queries.ListFranchisesForGame(ctx, gameID)
	if err != nil {
		return GameCatalogData{}, fmt.Errorf("list franchises for game: %w", err)
	}

	return GameCatalogData{
		Platforms:  platforms,
		Releases:   releases,
		Genres:     genres,
		Themes:     themes,
		GameModes:  gameModes,
		Developers: developers,
		Publishers: publishers,
		Series:     series,
		Franchises: franchises,
	}, nil
}

// findUserGame returns the library or wishlist entry of the user for the game with the internal ID gameID, or nil if
// the game is in neither. Returns an error if the query fails.
func (s *Store) findUserGame(ctx context.Context, userID, gameID int64) (*dbgen.UserGame, error) {
	userGame, err := s.queries.GetUserGame(ctx, dbgen.GetUserGameParams{
		UserID: userID,
		GameID: gameID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user game: %w", err)
	}
	return &userGame, nil
}

// addBaseGameData adds the data that only a base game has to overview: its DLC, and with a userGame also the owned
// platforms and the DLC of each copy. Returns an error if a query fails.
func (s *Store) addBaseGameData(
	ctx context.Context,
	userID int64,
	userGame *dbgen.UserGame,
	overview *GameOverview,
) error {
	dlcRows, err := s.queries.ListDLCGames(ctx, dbgen.ListDLCGamesParams{
		UserID:       userID,
		ParentIgdbID: &overview.Game.IgdbID,
		GameTypes:    dlcGameTypes(),
	})
	if err != nil {
		return fmt.Errorf("list dlc games: %w", err)
	}

	overview.DLCs = make([]GameDLC, 0, len(dlcRows))
	for _, row := range dlcRows {
		overview.DLCs = append(overview.DLCs, GameDLC{
			Game:      row.Game,
			InLibrary: row.InLibrary,
			Status:    gameStatusFrom(row.Status),
		})
	}

	if userGame == nil {
		return nil
	}

	ownedPlatforms, err := s.queries.ListPlatformsForUserGameID(ctx, userGame.ID)
	if err != nil {
		return fmt.Errorf("list owned platforms: %w", err)
	}
	overview.OwnedPlatforms = ownedPlatforms

	ownedCopyDLCs, err := s.queries.ListOwnedCopyDLCs(ctx, dbgen.ListOwnedCopyDLCsParams{
		UserGameID:   userGame.ID,
		ParentIgdbID: &overview.Game.IgdbID,
		GameTypes:    dlcGameTypes(),
	})
	if err != nil {
		return fmt.Errorf("list owned copy dlcs: %w", err)
	}
	for _, ownedCopyDLC := range ownedCopyDLCs {
		overview.CopyDLCs[ownedCopyDLC.PlatformIgdbID] = append(overview.CopyDLCs[ownedCopyDLC.PlatformIgdbID], CopyDLC{
			Game:  ownedCopyDLC.Game,
			Owned: ownedCopyDLC.Owned,
		})
	}

	return nil
}

// addDLCData adds the data that only a DLC has to overview: its base game, whether the user has that base game in the
// library, and the copies of the base game on which the user owns the DLC. Returns an error if a query fails.
func (s *Store) addDLCData(ctx context.Context, userID int64, overview *GameOverview) error {
	if overview.Game.ParentIgdbID != nil {
		parent, err := s.queries.GetGameByIGDBID(ctx, *overview.Game.ParentIgdbID)
		switch {
		case err == nil:
			overview.Parent = &parent
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("get parent game: %w", err)
		}
	}

	if overview.Parent != nil {
		parentUserGame, err := s.findUserGame(ctx, userID, overview.Parent.ID)
		if err != nil {
			return fmt.Errorf("get parent user game: %w", err)
		}
		overview.ParentInLibrary = parentUserGame != nil && !parentUserGame.Wishlisted
	}

	ownedPlatforms, err := s.queries.ListPlatformsForOwnedDLC(ctx, dbgen.ListPlatformsForOwnedDLCParams{
		UserID:    userID,
		DlcGameID: overview.Game.ID,
	})
	if err != nil {
		return fmt.Errorf("list owned platforms dlc: %w", err)
	}
	overview.OwnedPlatforms = ownedPlatforms

	return nil
}
