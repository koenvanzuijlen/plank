package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// ErrUserGameNotFound is returned when a game is not in the user's library or wishlist, or when an action needs a
// library entry and the game is only on the wishlist.
var ErrUserGameNotFound = errors.New("game not found in library")

// ErrGameNotInCatalog is returned when a game isn't in the catalog: it hasn't been fetched from IGDB yet.
var ErrGameNotInCatalog = errors.New("game not in the catalog")

// GameOverview is a catalog game with everything the game page shows. Platforms are the platforms the game is released
// on, from the catalog. Releases are the release platforms with their release dates, earliest first, with
// unknown dates last. Genres, Themes, GameModes, Series and Franchises are sorted by name. Developers and Publishers
// are the companies with that role, sorted by name; one company can be in both. UserGame is the user's library or
// wishlist entry, or nil if the game is in neither. OwnedPlatforms are the platforms of the user's copies (for DLC:
// the base game's copies it is owned on). DLCs and Parent come from the catalog; DLCs are sorted newest first, with
// undated DLC last. Parent is nil for a DLC whose base game isn't in the catalog, or that has no base game in IGDB.
// ParentInLibrary reports whether that base game is in the user's library (not on the wishlist). CopyDLCs lists, per
// owned copy, the DLC released on its platform. CopyDLCs and Playthroughs need a user game and are empty without one.
type GameOverview struct {
	Game            dbgen.Game
	Platforms       []dbgen.Platform
	Releases        []GameRelease
	Genres          []dbgen.Genre
	Themes          []dbgen.Theme
	GameModes       []dbgen.GameMode
	Developers      []dbgen.Company
	Publishers      []dbgen.Company
	Series          []dbgen.Series
	Franchises      []dbgen.Franchise
	UserGame        *dbgen.UserGame
	OwnedPlatforms  []dbgen.Platform
	DLCs            []GameDLC
	Parent          *dbgen.Game
	ParentInLibrary bool
	CopyDLCs        map[int64][]CopyDLC // key: platform IGDB ID
	Playthroughs    []PlaythroughEntry
}

// GetGame returns the overview of the catalog game with the given IGDB ID for the user. A game that isn't in the
// user's library or wishlist has a nil UserGame. Returns ErrGameNotInCatalog if the game isn't in the catalog.
func (s *Store) GetGame(ctx context.Context, userID, igdbID int64) (GameOverview, error) {
	game, err := s.queries.GetGameByIGDBID(ctx, igdbID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GameOverview{}, ErrGameNotInCatalog
		}
		return GameOverview{}, fmt.Errorf("get game by igdb id: %w", err)
	}

	platforms, err := s.queries.ListPlatformsForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list platforms for game: %w", err)
	}

	releaseRows, err := s.queries.ListPlatformReleasesForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list platform releases for game: %w", err)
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

	genres, err := s.queries.ListGenresForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list genres for game: %w", err)
	}

	themes, err := s.queries.ListThemesForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list themes for game: %w", err)
	}

	gameModes, err := s.queries.ListGameModesForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list game modes for game: %w", err)
	}

	developers, err := s.queries.ListDevelopersForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list developers for game: %w", err)
	}

	publishers, err := s.queries.ListPublishersForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list publishers for game: %w", err)
	}

	series, err := s.queries.ListSeriesForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list series for game: %w", err)
	}

	franchises, err := s.queries.ListFranchisesForGame(ctx, game.ID)
	if err != nil {
		return GameOverview{}, fmt.Errorf("list franchises for game: %w", err)
	}

	var userGame *dbgen.UserGame
	found, err := s.queries.GetUserGame(ctx, dbgen.GetUserGameParams{
		UserID: userID,
		GameID: game.ID,
	})
	switch {
	case err == nil:
		userGame = &found
	case !errors.Is(err, sql.ErrNoRows):
		return GameOverview{}, fmt.Errorf("get user game: %w", err)
	}

	isDLC := igdb.GameType(game.GameType).DLC()

	var dlcs []GameDLC
	copyDLCs := make(map[int64][]CopyDLC)
	var parentGame *dbgen.Game
	var ownedPlatforms []dbgen.Platform
	var parentInLibrary bool
	if !isDLC {
		dlcRows, err := s.queries.ListDLCGames(ctx, dbgen.ListDLCGamesParams{
			UserID:       userID,
			ParentIgdbID: &igdbID,
			GameTypes:    dlcGameTypes(),
		})
		if err != nil {
			return GameOverview{}, fmt.Errorf("list dlc games: %w", err)
		}
		dlcs = make([]GameDLC, 0, len(dlcRows))
		for _, row := range dlcRows {
			dlcs = append(dlcs, GameDLC{
				Game:      row.Game,
				InLibrary: row.InLibrary,
				Status:    gameStatusFrom(row.Status),
			})
		}

		if userGame != nil {
			ownedPlatforms, err = s.queries.ListPlatformsForUserGameID(ctx, userGame.ID)
			if err != nil {
				return GameOverview{}, fmt.Errorf("list owned platforms: %w", err)
			}

			ownedCopyDLCs, err := s.queries.ListOwnedCopyDLCs(ctx, dbgen.ListOwnedCopyDLCsParams{
				UserGameID:   userGame.ID,
				ParentIgdbID: &igdbID,
				GameTypes:    dlcGameTypes(),
			})
			if err != nil {
				return GameOverview{}, fmt.Errorf("list owned copy dlcs: %w", err)
			}
			for _, ownedCopyDLC := range ownedCopyDLCs {
				copyDLCs[ownedCopyDLC.PlatformIgdbID] = append(copyDLCs[ownedCopyDLC.PlatformIgdbID], CopyDLC{
					Game:  ownedCopyDLC.Game,
					Owned: ownedCopyDLC.Owned,
				})
			}
		}
	} else {
		if game.ParentIgdbID != nil {
			parent, err := s.queries.GetGameByIGDBID(ctx, *game.ParentIgdbID)
			switch {
			case err == nil:
				parentGame = &parent
			case !errors.Is(err, sql.ErrNoRows):
				return GameOverview{}, fmt.Errorf("get parent game: %w", err)
			}
		}

		if parentGame != nil {
			parentUserGame, err := s.queries.GetUserGame(ctx, dbgen.GetUserGameParams{
				UserID: userID,
				GameID: parentGame.ID,
			})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return GameOverview{}, fmt.Errorf("get parent user game: %w", err)
			}
			parentInLibrary = !errors.Is(err, sql.ErrNoRows) && !parentUserGame.Wishlisted
		}

		ownedPlatforms, err = s.queries.ListPlatformsForOwnedDLC(ctx, dbgen.ListPlatformsForOwnedDLCParams{
			UserID:    userID,
			DlcGameID: game.ID,
		})
		if err != nil {
			return GameOverview{}, fmt.Errorf("list owned platforms dlc: %w", err)
		}
	}

	var playthroughs []PlaythroughEntry
	if userGame != nil {
		playthroughRows, err := s.queries.ListPlaythroughsForUserGameID(ctx, userGame.ID)
		if err != nil {
			return GameOverview{}, fmt.Errorf("list playthroughs: %w", err)
		}
		playthroughs = make([]PlaythroughEntry, 0, len(playthroughRows))
		for _, row := range playthroughRows {
			playthroughs = append(playthroughs, PlaythroughEntry(row))
		}
	}

	return GameOverview{
		Game:            game,
		Platforms:       platforms,
		Releases:        releases,
		Genres:          genres,
		Themes:          themes,
		GameModes:       gameModes,
		Developers:      developers,
		Publishers:      publishers,
		Series:          series,
		Franchises:      franchises,
		DLCs:            dlcs,
		UserGame:        userGame,
		OwnedPlatforms:  ownedPlatforms,
		Playthroughs:    playthroughs,
		CopyDLCs:        copyDLCs,
		Parent:          parentGame,
		ParentInLibrary: parentInLibrary,
	}, nil
}

// LibraryEntry is one game in the user's library, with all platforms it is owned on (for DLC: the base game's copies it
// is owned on). Rating is 0 for a game without a rating. LastStartedAt and LastFinishedAt are the latest playthrough
// dates, or nil if there are none.
type LibraryEntry struct {
	Game           dbgen.Game
	Status         GameStatus
	Rating         int64
	AddedAt        time.Time
	Platforms      []string
	LastStartedAt  *time.Time
	LastFinishedAt *time.Time
}

// ListLibrary returns the user's library (games and DLC, owned or not, excluding the wishlist), sorted by title. A game
// owned on several platforms appears once with a list of platforms, and the platform list can be empty.
func (s *Store) ListLibrary(ctx context.Context, userID int64) ([]LibraryEntry, error) {
	games, err := s.queries.ListLibraryGames(ctx, dbgen.ListLibraryGamesParams{
		UserID:       userID,
		DlcGameTypes: dlcGameTypes(),
	})
	if err != nil {
		return nil, fmt.Errorf("list library games: %w", err)
	}

	dlcs, err := s.queries.ListLibraryDLCs(ctx, dbgen.ListLibraryDLCsParams{
		UserID:    userID,
		GameTypes: dlcGameTypes(),
	})
	if err != nil {
		return nil, fmt.Errorf("list library dlcs: %w", err)
	}

	// Group library games by user game ID, so that each game appears once with all its platforms aggregated.
	library := make([]LibraryEntry, 0, len(games)+len(dlcs))
	indexByUserGame := make(map[int64]int)
	add := func(ug dbgen.UserGame, g dbgen.Game, platform *string) {
		idx, ok := indexByUserGame[ug.ID]
		if !ok {
			idx = len(library)
			library = append(library, LibraryEntry{
				Game:      g,
				Status:    gameStatusFrom(ug.Status),
				Rating:    ratingFrom(ug.Rating),
				AddedAt:   ug.AddedAt,
				Platforms: []string{},
			})
			indexByUserGame[ug.ID] = idx
		}
		if platform != nil {
			library[idx].Platforms = append(library[idx].Platforms, *platform)
		}
	}

	for _, game := range games {
		add(game.UserGame, game.Game, game.PlatformName)
	}
	for _, dlc := range dlcs {
		add(dlc.UserGame, dlc.Game, dlc.PlatformName)
	}

	for _, entry := range library {
		slices.Sort(entry.Platforms)
	}

	// Fill in the last started and finished dates for each library entry based on playthroughs.
	playthroughDates, err := s.queries.ListPlaythroughDates(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list playthrough dates: %w", err)
	}

	for _, pt := range playthroughDates {
		idx, ok := indexByUserGame[pt.UserGameID]
		if !ok {
			continue
		}
		entry := &library[idx]
		entry.LastStartedAt = latest(entry.LastStartedAt, pt.StartedAt)
		entry.LastFinishedAt = latest(entry.LastFinishedAt, pt.FinishedAt)
	}

	slices.SortFunc(library, func(a, b LibraryEntry) int {
		return cmp.Or(
			cmp.Compare(a.Game.Title, b.Game.Title),
			cmp.Compare(a.Game.IgdbID, b.Game.IgdbID),
		)
	})

	return library, nil
}

// AddToLibrary adds a game to the user's library, and caches game in the catalog (see saveCatalogGame). A new library
// entry gets status backlog; an existing one keeps its status and is taken off the wishlist. If platformIGDBID is not
// nil, the user's copy on that platform is added too. Without a platform the game is in the library without being
// owned, and adding it again is a no-op. now is the fetch time of the game and the date of the new entry. Returns
// ErrPlatformNotForGame if the platform isn't in game.Platforms, or ErrAlreadyOwnedOnPlatform if the copy already
// exists; nothing is saved then.
func (s *Store) AddToLibrary(
	ctx context.Context,
	userID int64,
	game CatalogGame,
	platformIGDBID *int64,
	now time.Time,
) error {
	if platformIGDBID != nil {
		onPlatform := slices.ContainsFunc(game.Platforms, func(p CatalogPlatform) bool {
			return p.IGDBID == *platformIGDBID
		})
		if !onPlatform {
			return ErrPlatformNotForGame
		}
	}

	return s.inTx(ctx, func(q *dbgen.Queries) error {
		storedGame, err := saveCatalogGame(ctx, q, game, now)
		if err != nil {
			return fmt.Errorf("save game: %w", err)
		}

		userGame, err := q.UpsertLibraryUserGame(ctx, dbgen.UpsertLibraryUserGameParams{
			UserID:  userID,
			GameID:  storedGame.ID,
			Status:  GameStatusBacklog.StringPtr(),
			AddedAt: now,
		})
		if err != nil {
			return fmt.Errorf("upsert user game: %w", err)
		}

		if platformIGDBID != nil {
			platformID, err := platformIDFor(ctx, q, platformIGDBID)
			if err != nil {
				return fmt.Errorf("get platform ID: %w", err)
			}

			_, err = q.CreateOwnedCopy(ctx, dbgen.CreateOwnedCopyParams{
				UserGameID: userGame.ID,
				PlatformID: *platformID,
			})
			if err != nil {
				if isUniqueViolation(err) {
					return ErrAlreadyOwnedOnPlatform
				}
				return fmt.Errorf("create owned copy: %w", err)
			}
		}

		return nil
	})
}

// GameDetails are the fields of a library game that UpdateGameDetails overwrites. A nil field is cleared.
type GameDetails struct {
	Status GameStatus
	Rating *int64
	Notes  *string
}

// UpdateGameDetails updates the status, rating and notes of a library game. Every field is overwritten; nil clears it.
// Returns ErrInvalidGameStatus if the status is unknown, or ErrUserGameNotFound if the game isn't in the library.
func (s *Store) UpdateGameDetails(ctx context.Context, userID, igdbID int64, details GameDetails) error {
	if !details.Status.Valid() {
		return ErrInvalidGameStatus
	}
	updatedRows, err := s.queries.UpdateUserGameDetails(ctx, dbgen.UpdateUserGameDetailsParams{
		Status: details.Status.StringPtr(),
		Rating: details.Rating,
		Notes:  details.Notes,
		UserID: userID,
		IgdbID: igdbID,
	})
	if err != nil {
		return fmt.Errorf("update user game details: %w", err)
	}
	if updatedRows == 0 {
		return ErrUserGameNotFound
	}
	return nil
}

// LibraryEdit holds the changes of a mass edit, see EditLibraryGames. A nil field stays unchanged. Status is the new
// status of the games, and GameListID is the ID of the list that the games are added to.
type LibraryEdit struct {
	Status     *GameStatus
	GameListID *int64
}

// EditLibraryGames applies edit to the user's library games with the given IGDB IDs, in one transaction. Games that are
// not in the library, including wishlisted games, are skipped. A game that is already in the list keeps its first
// date; the other games get addedAt. An edit without changes or an empty ID list does nothing. Returns
// ErrInvalidGameStatus if the status is unknown, or ErrGameListNotFound if the user has no list with the ID
// GameListID; nothing changes then.
func (s *Store) EditLibraryGames(
	ctx context.Context,
	userID int64,
	igdbIDs []int64,
	edit LibraryEdit,
	addedAt time.Time,
) error {
	if edit.Status != nil && !edit.Status.Valid() {
		return ErrInvalidGameStatus
	}
	if len(igdbIDs) == 0 || (edit.Status == nil && edit.GameListID == nil) {
		return nil
	}

	return s.inTx(ctx, func(q *dbgen.Queries) error {
		if edit.GameListID != nil {
			_, err := getGameList(ctx, q, userID, *edit.GameListID)
			if err != nil {
				return fmt.Errorf("check list owner: %w", err)
			}
		}

		if edit.Status != nil {
			err := q.UpdateLibraryUserGamesStatus(ctx, dbgen.UpdateLibraryUserGamesStatusParams{
				UserID:  userID,
				Status:  edit.Status.StringPtr(),
				IgdbIds: igdbIDs,
			})
			if err != nil {
				return fmt.Errorf("update library user games status: %w", err)
			}
		}

		if edit.GameListID != nil {
			gameIDs, err := q.ListLibraryUserGamesGameIDs(ctx, dbgen.ListLibraryUserGamesGameIDsParams{
				UserID:  userID,
				IgdbIds: igdbIDs,
			})
			if err != nil {
				return fmt.Errorf("list library user games game ids: %w", err)
			}

			for _, gameID := range gameIDs {
				err = q.CreateGameListItem(ctx, dbgen.CreateGameListItemParams{
					GameID:     gameID,
					GameListID: *edit.GameListID,
					AddedAt:    addedAt,
				})
				if err != nil {
					return fmt.Errorf("create game list item: %w", err)
				}
			}
		}

		return nil
	})
}

// RemoveUserGame removes a game from the user's library (wishlisted false) or wishlist (wishlisted true). What else
// goes with it depends on the entry:
//   - A library game: its copies, the DLC ownership on those copies, its playthroughs, and the library entries of its
//     DLC (in the same transaction, since no foreign key links them).
//   - A library DLC: its status, rating and playthroughs. Ownership of the DLC on the base game's copies is kept.
//   - A wishlisted game: only the wishlist entry.
//
// Catalog data (games, platforms, cached DLC lists) stays until the next scheduled refresh deletes the games that
// nobody uses (DeleteUnusedGames). The game stays in the lists of the user. Returns ErrUserGameNotFound if the game
// isn't in the given list; nothing is removed then.
func (s *Store) RemoveUserGame(ctx context.Context, userID, igdbID int64, wishlisted bool) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		entry, err := q.GetUserGameByIGDBID(ctx, dbgen.GetUserGameByIGDBIDParams{
			UserID: userID,
			IgdbID: igdbID,
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrUserGameNotFound
			}
			return fmt.Errorf("get user game by igdb id: %w", err)
		}

		if entry.UserGame.Wishlisted != wishlisted {
			return ErrUserGameNotFound
		}

		if !igdb.GameType(entry.Game.GameType).DLC() {
			err = q.DeleteLibraryDLCs(ctx, dbgen.DeleteLibraryDLCsParams{
				UserID:       userID,
				ParentIgdbID: &igdbID,
				DlcGameTypes: dlcGameTypes(),
			})
			if err != nil {
				return fmt.Errorf("delete library dlcs: %w", err)
			}
		}

		err = q.DeleteUserGame(ctx, entry.UserGame.ID)
		if err != nil {
			return fmt.Errorf("delete user game: %w", err)
		}

		return nil
	})
}

// getLibraryUserGame retrieves a user's library entry by its IGDB ID, owned or not. Returns ErrUserGameNotFound if the
// game is not in the library, including when it is only on the wishlist.
func getLibraryUserGame(ctx context.Context, q *dbgen.Queries, userID, igdbID int64) (dbgen.UserGame, error) {
	entry, err := q.GetUserGameByIGDBID(ctx, dbgen.GetUserGameByIGDBIDParams{UserID: userID, IgdbID: igdbID})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return dbgen.UserGame{}, ErrUserGameNotFound
		}
		return dbgen.UserGame{}, fmt.Errorf("get user game by igdb id: %w", err)
	}
	if entry.UserGame.Wishlisted {
		return dbgen.UserGame{}, ErrUserGameNotFound
	}
	return entry.UserGame, nil
}
