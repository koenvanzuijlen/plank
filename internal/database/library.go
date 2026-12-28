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
// nil, the user's copy on that platform is added too. A copy that exists counts as success. Without a platform the game
// is in the library without being owned. A repeated add saves the current data of the game. now is the fetch time of
// the game and the date of the new entry. Returns ErrPlatformNotForGame if the platform isn't in game.Platforms;
// nothing is saved then.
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

			return createOwnedCopy(ctx, q, userGame.ID, *platformID)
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

// RemoveFromLibrary removes a game from the user's library. A game that is not in the library, or that is on the
// wishlist, counts as success and is not changed. What else goes with it depends on the game:
//   - A base game: its copies, the DLC ownership on those copies, its playthroughs, and the library entries of its DLC
//     (in the same transaction, since no foreign key links them).
//   - A DLC: its status, rating and playthroughs. Ownership of the DLC on the base game's copies is kept.
//
// Catalog data stays until the next scheduled refresh deletes the games that nobody uses (DeleteUnusedGames). The game
// stays in the lists of the user.
func (s *Store) RemoveFromLibrary(ctx context.Context, userID, igdbID int64) error {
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

		if entry.UserGame.Wishlisted {
			return nil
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

// UserGameState is the relation of a user with one game. The zero value means that the game is neither in the
// library nor on the wishlist. Status and Rating are empty for a game that is not in the library or not rated.
type UserGameState struct {
	InLibrary  bool
	Wishlisted bool
	Status     GameStatus
	Rating     int64
}

// ListUserGameStates returns the state of each game with one of igdbIDs in the library and on the wishlist of the
// user, keyed by IGDB ID. A game that the user does not have is not in the map; its lookup gives the zero value.
func (s *Store) ListUserGameStates(ctx context.Context, userID int64, igdbIDs []int64) (map[int64]UserGameState, error) {
	rows, err := s.queries.ListUserGamesByIGDBIDs(ctx, dbgen.ListUserGamesByIGDBIDsParams{
		UserID:  userID,
		IgdbIds: igdbIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("list user games by igdb ids: %w", err)
	}

	result := make(map[int64]UserGameState, len(rows))
	for _, row := range rows {
		result[row.IgdbID] = UserGameState{
			InLibrary:  !row.Wishlisted,
			Wishlisted: row.Wishlisted,
			Status:     gameStatusFrom(row.Status),
			Rating:     ratingFrom(row.Rating),
		}
	}

	return result, nil
}

// ratingFrom converts the nullable rating column to a rating. A nil rating becomes 0, which means not rated.
func ratingFrom(rating *int64) int64 {
	if rating != nil {
		return *rating
	}
	return 0
}

// latest returns the later of current and candidate, handling nil values as absent dates. If both are nil, returns nil.
func latest(current, candidate *time.Time) *time.Time {
	if current == nil {
		return candidate
	}
	if candidate == nil {
		return current
	}
	if candidate.After(*current) {
		return candidate
	}
	return current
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
