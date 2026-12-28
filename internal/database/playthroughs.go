package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// ErrPlaythroughNotFound is returned when a playthrough doesn't exist or doesn't belong to the given game.
var ErrPlaythroughNotFound = errors.New("playthrough not found")

// ErrInvalidPlaythroughDates is returned when playthrough dates don't fit its outcome: a finished date while playing,
// or finished before started.
var ErrInvalidPlaythroughDates = errors.New("invalid playthrough dates")

// ErrInvalidPlaythroughOutcome is returned when an invalid playthrough outcome is provided.
var ErrInvalidPlaythroughOutcome = errors.New("invalid playthrough outcome")

// PlaythroughOutcome is the outcome of a playthrough, one of the PlaythroughOutcome constants.
type PlaythroughOutcome string

// The playthrough outcomes. Values are stored as text and validated in Go (Valid).
const (
	PlaythroughOutcomePlaying   PlaythroughOutcome = "playing"
	PlaythroughOutcomeCompleted PlaythroughOutcome = "completed"
	PlaythroughOutcomeShelved   PlaythroughOutcome = "shelved"
	PlaythroughOutcomeRetired   PlaythroughOutcome = "retired"
	PlaythroughOutcomeAbandoned PlaythroughOutcome = "abandoned"
)

// PlaythroughOutcomes contains all possible playthrough outcomes, in the order they should be displayed.
var PlaythroughOutcomes = []PlaythroughOutcome{
	PlaythroughOutcomePlaying,
	PlaythroughOutcomeCompleted,
	PlaythroughOutcomeShelved,
	PlaythroughOutcomeRetired,
	PlaythroughOutcomeAbandoned,
}

// Valid reports whether o is a known playthrough outcome.
func (o PlaythroughOutcome) Valid() bool {
	return slices.Contains(PlaythroughOutcomes, o)
}

// PlaythroughEntry is a playthrough with the platform it is played on. PlatformName and PlatformIgdbID are nil for a
// playthrough without a platform.
type PlaythroughEntry struct {
	Playthrough    dbgen.Playthrough
	PlatformName   *string
	PlatformIgdbID *int64
}

// StartPlaythrough starts a playthrough of a library game, optionally named and on a platform. If the game has not
// been started (see GameStatus.notStarted), its status becomes playing. Returns ErrUserGameNotFound if the game isn't
// in the library, or ErrPlatformNotFound if the platform isn't in the catalog.
func (s *Store) StartPlaythrough(
	ctx context.Context,
	userID,
	igdbID int64,
	platformIGDBID *int64,
	name *string,
	startedAt time.Time,
) (dbgen.Playthrough, error) {
	var playthrough dbgen.Playthrough
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		userGame, err := getLibraryUserGame(ctx, q, userID, igdbID)
		if err != nil {
			return fmt.Errorf("get library user game: %w", err)
		}

		platformID, err := platformIDFor(ctx, q, platformIGDBID)
		if err != nil {
			return fmt.Errorf("resolve platform: %w", err)
		}

		startedAtDate := dateOf(startedAt)
		playthrough, err = q.CreatePlaythrough(ctx, dbgen.CreatePlaythroughParams{
			UserGameID: userGame.ID,
			PlatformID: platformID,
			Name:       name,
			StartedAt:  &startedAtDate,
		})
		if err != nil {
			return fmt.Errorf("create playthrough: %w", err)
		}

		if gameStatusFrom(userGame.Status).notStarted() {
			err = q.UpdateUserGameStatus(ctx, dbgen.UpdateUserGameStatusParams{
				ID:     userGame.ID,
				Status: GameStatusPlaying.StringPtr(),
			})
			if err != nil {
				return fmt.Errorf("update user game status: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return dbgen.Playthrough{}, err
	}

	return playthrough, nil
}

// SetPlaythroughOutcome sets the outcome of a playthrough and updates finished_at to match. When this ends the last
// playing playthrough of a game that is playing, the game status becomes the outcome. When this resumes a shelved
// playthrough of a shelved game, the game status becomes playing. Setting the same outcome again is a no-op. Returns
// ErrInvalidPlaythroughOutcome if the outcome is unknown, ErrUserGameNotFound if the game isn't in the library, or
// ErrPlaythroughNotFound if the playthrough doesn't belong to it.
func (s *Store) SetPlaythroughOutcome(
	ctx context.Context,
	userID,
	igdbID,
	playthroughID int64,
	outcome PlaythroughOutcome,
	changedAt time.Time,
) error {
	if !outcome.Valid() {
		return ErrInvalidPlaythroughOutcome
	}

	return s.inTx(ctx, func(q *dbgen.Queries) error {
		userGame, err := getLibraryUserGame(ctx, q, userID, igdbID)
		if err != nil {
			return fmt.Errorf("get library user game: %w", err)
		}

		playthrough, err := getPlaythrough(ctx, q, userGame.ID, playthroughID)
		if err != nil {
			return fmt.Errorf("find playthrough: %w", err)
		}

		currentOutcome := PlaythroughOutcome(playthrough.Outcome)
		if currentOutcome == outcome {
			return nil
		}

		err = q.UpdatePlaythroughOutcome(ctx, dbgen.UpdatePlaythroughOutcomeParams{
			ID:         playthroughID,
			Outcome:    string(outcome),
			FinishedAt: finishedAtFor(currentOutcome, outcome, playthrough.FinishedAt, dateOf(changedAt)),
		})
		if err != nil {
			return fmt.Errorf("update playthrough outcome: %w", err)
		}

		playingCount, err := q.CountPlayingPlaythroughs(ctx, userGame.ID)
		if err != nil {
			return fmt.Errorf("count playthroughs: %w", err)
		}

		nextStatus, ok := statusAfterOutcomeChange(currentOutcome, outcome, gameStatusFrom(userGame.Status), playingCount)
		if ok {
			err = q.UpdateUserGameStatus(ctx, dbgen.UpdateUserGameStatusParams{
				ID:     userGame.ID,
				Status: nextStatus.StringPtr(),
			})
			if err != nil {
				return fmt.Errorf("update user game status: %w", err)
			}
		}

		return nil
	})
}

// PlaythroughDetails are the fields of a playthrough that UpdatePlaythroughDetails overwrites. A nil field is cleared.
type PlaythroughDetails struct {
	PlatformIGDBID *int64
	Name           *string
	StartedAt      *time.Time
	FinishedAt     *time.Time
}

// UpdatePlaythroughDetails updates the name, platform and dates of a playthrough. Every field is overwritten; nil
// clears it. Returns ErrUserGameNotFound if the game isn't in the library, ErrPlaythroughNotFound if the playthrough
// doesn't belong to it, ErrInvalidPlaythroughDates if the dates don't fit its outcome, or ErrPlatformNotFound if the
// platform isn't in the catalog.
func (s *Store) UpdatePlaythroughDetails(ctx context.Context, userID, igdbID, playthroughID int64, details PlaythroughDetails) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		userGame, err := getLibraryUserGame(ctx, q, userID, igdbID)
		if err != nil {
			return fmt.Errorf("get library user game: %w", err)
		}

		playthrough, err := getPlaythrough(ctx, q, userGame.ID, playthroughID)
		if err != nil {
			return fmt.Errorf("find playthrough: %w", err)
		}

		startedAtDate := optionalDateOf(details.StartedAt)
		finishedAtDate := optionalDateOf(details.FinishedAt)
		if !validPlaythroughDates(PlaythroughOutcome(playthrough.Outcome), startedAtDate, finishedAtDate) {
			return ErrInvalidPlaythroughDates
		}

		platformID, err := platformIDFor(ctx, q, details.PlatformIGDBID)
		if err != nil {
			return fmt.Errorf("resolve platform: %w", err)
		}

		err = q.UpdatePlaythroughDetails(ctx, dbgen.UpdatePlaythroughDetailsParams{
			ID:         playthroughID,
			Name:       details.Name,
			PlatformID: platformID,
			StartedAt:  startedAtDate,
			FinishedAt: finishedAtDate,
		})
		if err != nil {
			return fmt.Errorf("update playthrough: %w", err)
		}

		return nil
	})
}

// DeletePlaythrough deletes a playthrough of a library game. The game status is not changed. A playthrough that does
// not exist, or that belongs to another game, counts as success and is not changed. Returns ErrUserGameNotFound if the
// game isn't in the library.
func (s *Store) DeletePlaythrough(
	ctx context.Context,
	userID,
	igdbID,
	playthroughID int64,
) error {
	userGame, err := getLibraryUserGame(ctx, s.queries, userID, igdbID)
	if err != nil {
		return fmt.Errorf("get library user game: %w", err)
	}

	_, err = s.queries.DeletePlaythrough(ctx, dbgen.DeletePlaythroughParams{
		ID:         playthroughID,
		UserGameID: userGame.ID,
	})
	if err != nil {
		return fmt.Errorf("delete playthrough: %w", err)
	}

	return nil
}

// dateOf returns the calendar date of t in its own location, as midnight UTC
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// getPlaythrough retrieves the playthrough with the ID playthroughID of the library entry with the ID userGameID.
// Returns ErrPlaythroughNotFound if the playthrough does not exist or belongs to another entry.
func getPlaythrough(ctx context.Context, q *dbgen.Queries, userGameID, playthroughID int64) (dbgen.Playthrough, error) {
	playthrough, err := q.GetPlaythrough(ctx, dbgen.GetPlaythroughParams{
		ID:         playthroughID,
		UserGameID: userGameID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return dbgen.Playthrough{}, ErrPlaythroughNotFound
		}
		return dbgen.Playthrough{}, fmt.Errorf("get playthrough: %w", err)
	}
	return playthrough, nil
}

// finishedAtFor returns finished_at after a playthrough's outcome changes from `from` to `to`: now when it leaves
// playing, nil when it goes back to playing, and current otherwise.
func finishedAtFor(from, to PlaythroughOutcome, current *time.Time, now time.Time) *time.Time {
	if from == PlaythroughOutcomePlaying && to != PlaythroughOutcomePlaying {
		return &now
	}
	if from != PlaythroughOutcomePlaying && to == PlaythroughOutcomePlaying {
		return nil
	}
	return current
}

// statusAfterOutcomeChange returns the game status after a playthrough's outcome changes from `from` to `to`, and
// whether it changes at all. playingCount is the number of playthroughs of the game in progress after the change. When
// the last playing playthrough of a game that is playing ends, the status becomes the outcome. When a shelved
// playthrough of a shelved game goes back to playing, the status becomes playing.
func statusAfterOutcomeChange(from, to PlaythroughOutcome, status GameStatus, playingCount int64) (GameStatus, bool) {
	ended := from == PlaythroughOutcomePlaying && to != PlaythroughOutcomePlaying
	if ended && status == GameStatusPlaying && playingCount == 0 {
		return GameStatus(to), true
	}

	resumed := from == PlaythroughOutcomeShelved && to == PlaythroughOutcomePlaying
	if resumed && status == GameStatusShelved {
		return GameStatusPlaying, true
	}

	return status, false
}

// optionalDateOf returns the calendar date of t in its own location, as midnight UTC. Returns nil if the input is nil.
func optionalDateOf(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	return new(dateOf(*t))
}

// validPlaythroughDates reports whether the dates fit a playthrough with the given outcome: no finished date while
// playing, and not finished before started. Both dates are optional.
func validPlaythroughDates(outcome PlaythroughOutcome, startedAt, finishedAt *time.Time) bool {
	if outcome == PlaythroughOutcomePlaying && finishedAt != nil {
		return false
	}
	if finishedAt != nil && startedAt != nil && finishedAt.Before(*startedAt) {
		return false
	}
	return true
}
