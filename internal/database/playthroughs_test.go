package database

import (
	"errors"
	"testing"
	"time"
)

func TestPlaythroughOutcomeValid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		outcome PlaythroughOutcome
		want    bool
	}{
		{"playing", PlaythroughOutcome("playing"), true},
		{"completed", PlaythroughOutcome("completed"), true},
		{"abandoned", PlaythroughOutcome("abandoned"), true},
		{"retired", PlaythroughOutcome("retired"), true},
		{"backlog", PlaythroughOutcome("backlog"), false},
		{"shelved", PlaythroughOutcome("shelved"), false},
		{"unknown", PlaythroughOutcome("unknown"), false},
		{"empty", PlaythroughOutcome(""), false},
		{"whitespace", PlaythroughOutcome(" playing"), false},
		{"capitalized", PlaythroughOutcome("Playing"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.outcome.Valid()
			if got != tt.want {
				t.Errorf("Valid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlaythroughOutcomeSubsetOfGameStatus(t *testing.T) {
	t.Parallel()
	for _, o := range PlaythroughOutcomes {
		t.Run(string(o), func(t *testing.T) {
			got := GameStatus(o).Valid()
			if !got {
				t.Errorf("GameStatus().Valid() = %v, want %v", got, true)
			}
		})
	}
}

func TestStartPlaythrough(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	platformIGDBID := int64(11)
	platformName := "Xbox"
	playthroughName := "Test PT"

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(platformIGDBID, platformName))
	err := store.AddToLibrary(ctx, 1, game, &platformIGDBID, time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	startedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	playthrough, err := store.StartPlaythrough(ctx, 1, 100, &platformIGDBID, &playthroughName, startedAt)
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}
	if playthrough.Name == nil || *playthrough.Name != playthroughName {
		t.Errorf("Name = %s, want %s", derefOrNil(playthrough.Name), playthroughName)
	}
	wantStartedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if playthrough.StartedAt == nil || !playthrough.StartedAt.Equal(wantStartedAt) {
		t.Errorf("StartedAt = %v, want %v", derefOrNil(playthrough.StartedAt), wantStartedAt)
	}
	if playthrough.Outcome != "playing" {
		t.Errorf("Outcome = %s, want %s", playthrough.Outcome, "playing")
	}

	pts, err := store.queries.ListPlaythroughsForUserGameID(ctx, playthrough.UserGameID)
	if err != nil {
		t.Fatalf("ListPlaythroughsForUserGameID() failed: %v", err)
	}
	if len(pts) != 1 {
		t.Fatalf("len(pts) = %d, want 1", len(pts))
	}
	if pts[0].PlatformName == nil || *pts[0].PlatformName != platformName {
		t.Errorf("PlatformName = %s, want %s", derefOrNil(pts[0].PlatformName), platformName)
	}

	if got := getUserGame(t, store, 100).Status; got != GameStatusPlaying {
		t.Errorf("Status = %q, want %q", got, GameStatusPlaying)
	}
}

func TestStartPlaythroughWithoutPlatformAndName(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	if playthrough.PlatformID != nil {
		t.Errorf("PlatformID = %d, want nil", derefOrNil(playthrough.PlatformID))
	}
	if playthrough.Name != nil {
		t.Errorf("Name = %s, want nil", derefOrNil(playthrough.Name))
	}
}

func TestStartPlaythroughNotInLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	_, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("StartPlaythrough() error = %v, want %v", err, ErrUserGameNotFound)
	}
}

func TestStartPlaythroughWishlistedGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Test Game"), time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	_, err = store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("StartPlaythrough() error = %v, want %v", err, ErrUserGameNotFound)
	}
}

func TestStartPlaythroughUnknownPlatform(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	unknownPlatformID := int64(999)
	_, err := store.StartPlaythrough(ctx, 1, 100, &unknownPlatformID, nil, time.Now().UTC())
	if !errors.Is(err, ErrPlatformNotFound) {
		t.Fatalf("StartPlaythrough() error = %v, want %v", err, ErrPlatformNotFound)
	}
}

func TestStartPlaythroughStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		status     GameStatus
		wantStatus GameStatus
	}{
		{"backlog becomes playing", GameStatusBacklog, GameStatusPlaying},
		{"uninterested becomes playing", GameStatusUninterested, GameStatusPlaying},
		{"shelved stays shelved", GameStatusShelved, GameStatusShelved},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)

			err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: tt.status})
			if err != nil {
				t.Fatalf("UpdateGameDetails() failed: %v", err)
			}

			_, err = store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
			if err != nil {
				t.Fatalf("StartPlaythrough() failed: %v", err)
			}

			if got := getUserGame(t, store, 100).Status; got != tt.wantStatus {
				t.Errorf("Status = %q, want %q", got, tt.wantStatus)
			}
		})
	}
}

func TestSetPlaythroughOutcome(t *testing.T) {
	t.Parallel()
	tests := []struct {
		outcome    PlaythroughOutcome
		wantStatus GameStatus
	}{
		{PlaythroughOutcomeCompleted, GameStatusCompleted},
		{PlaythroughOutcomeAbandoned, GameStatusAbandoned},
		{PlaythroughOutcomeRetired, GameStatusRetired},
	}

	for _, tt := range tests {
		t.Run(string(tt.outcome), func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)

			playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatalf("StartPlaythrough() failed: %v", err)
			}

			changedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, tt.outcome, changedAt)
			if err != nil {
				t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
			}

			details := getGame(t, store, 100)
			if !details.InLibrary {
				t.Fatal("InLibrary = false, want true")
			}
			got := onlyPlaythrough(t, details).Playthrough
			if got.Outcome != string(tt.outcome) {
				t.Errorf("Outcome = %v, want %v", got.Outcome, tt.outcome)
			}
			wantFinishedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
			if got.FinishedAt == nil || !got.FinishedAt.Equal(wantFinishedAt) {
				t.Errorf("FinishedAt = %v, want %v", derefOrNil(got.FinishedAt), wantFinishedAt)
			}
			if details.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", details.Status, tt.wantStatus)
			}
		})
	}
}

// TestSetPlaythroughOutcomeOtherPlaying checks that the game keeps the status playing when one of its two playthroughs
// is completed.
func TestSetPlaythroughOutcomeOtherPlaying(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}
	_, err = store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomeCompleted, time.Now().UTC())
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
	}

	if got := getUserGame(t, store, 100).Status; got != GameStatusPlaying {
		t.Errorf("Status = %q, want %q", got, GameStatusPlaying)
	}
}

// TestSetPlaythroughOutcomeReopen checks that a completed playthrough loses its finish date when its outcome goes back
// to playing.
func TestSetPlaythroughOutcomeReopen(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomeCompleted, time.Now().UTC())
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
	}

	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomePlaying, time.Now().UTC())
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
	}

	details := getGame(t, store, 100)
	got := onlyPlaythrough(t, details).Playthrough
	if got.Outcome != string(PlaythroughOutcomePlaying) {
		t.Errorf("Outcome = %v, want %v", got.Outcome, PlaythroughOutcomePlaying)
	}
	if got.FinishedAt != nil {
		t.Errorf("FinishedAt = %v, want nil", *got.FinishedAt)
	}
}

func TestSetPlaythroughOutcomeSameOutcomeTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	firstChangedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomeCompleted, firstChangedAt)
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
	}

	details := getGame(t, store, 100)
	before := onlyPlaythrough(t, details).Playthrough

	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomeCompleted, firstChangedAt.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() second call failed: %v", err)
	}

	details = getGame(t, store, 100)
	after := onlyPlaythrough(t, details).Playthrough
	if before.FinishedAt == nil || after.FinishedAt == nil || !after.FinishedAt.Equal(*before.FinishedAt) {
		t.Errorf("FinishedAt = %v, want %v", derefOrNil(after.FinishedAt), derefOrNil(before.FinishedAt))
	}
}

func TestSetPlaythroughOutcomeErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		igdbID  int64
		outcome PlaythroughOutcome
		wantErr error
	}{
		{"invalid outcome", 100, PlaythroughOutcome("invalid"), ErrInvalidPlaythroughOutcome},
		{"other game", 101, PlaythroughOutcomeCompleted, ErrPlaythroughNotFound},
		{"not in library", 999, PlaythroughOutcomeCompleted, ErrUserGameNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			addOwnedGame(t, store, 101)

			playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
			if err != nil {
				t.Fatalf("StartPlaythrough() failed: %v", err)
			}

			err = store.SetPlaythroughOutcome(ctx, 1, tt.igdbID, playthrough.ID, tt.outcome, time.Now().UTC())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetPlaythroughOutcome() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdatePlaythroughDetails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}
	err = store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, PlaythroughOutcomeCompleted, time.Now().UTC())
	if err != nil {
		t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
	}

	platformIGDBID := int64(11)
	name := "Updated PT"
	startedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	finishedAt := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	err = store.UpdatePlaythroughDetails(ctx, 1, 100, playthrough.ID, PlaythroughDetails{
		PlatformIGDBID: &platformIGDBID,
		Name:           &name,
		StartedAt:      &startedAt,
		FinishedAt:     &finishedAt,
	})
	if err != nil {
		t.Fatalf("UpdatePlaythroughDetails() failed: %v", err)
	}

	details := getGame(t, store, 100)
	got := onlyPlaythrough(t, details)
	if got.Playthrough.Name == nil || *got.Playthrough.Name != name {
		t.Errorf("Name = %v, want %v", derefOrNil(got.Playthrough.Name), name)
	}
	if got.PlatformName == nil || *got.PlatformName != "Xbox" {
		t.Errorf("PlatformName = %v, want %v", derefOrNil(got.PlatformName), "Xbox")
	}
	if got.Playthrough.StartedAt == nil || !got.Playthrough.StartedAt.Equal(startedAt) {
		t.Errorf("StartedAt = %v, want %v", derefOrNil(got.Playthrough.StartedAt), startedAt)
	}
	if got.Playthrough.FinishedAt == nil || !got.Playthrough.FinishedAt.Equal(finishedAt) {
		t.Errorf("FinishedAt = %v, want %v", derefOrNil(got.Playthrough.FinishedAt), finishedAt)
	}
}

func TestUpdatePlaythroughDetailsClearFields(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	platformIGDBID := int64(11)
	name := "Test PT"
	startedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	playthrough, err := store.StartPlaythrough(ctx, 1, 100, &platformIGDBID, &name, startedAt)
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.UpdatePlaythroughDetails(ctx, 1, 100, playthrough.ID, PlaythroughDetails{StartedAt: &startedAt})
	if err != nil {
		t.Fatalf("UpdatePlaythroughDetails() failed: %v", err)
	}

	details := getGame(t, store, 100)
	got := onlyPlaythrough(t, details)
	if got.Playthrough.Name != nil {
		t.Errorf("Name = %v, want nil", *got.Playthrough.Name)
	}
	if got.Playthrough.PlatformID != nil {
		t.Errorf("PlatformID = %v, want nil", *got.Playthrough.PlatformID)
	}
	if got.PlatformName != nil {
		t.Errorf("PlatformName = %v, want nil", *got.PlatformName)
	}
}

func TestUpdatePlaythroughDetailsErrors(t *testing.T) {
	t.Parallel()
	unknownPlatformID := int64(999)
	startedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	finishedAt := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		igdbID  int64
		details PlaythroughDetails
		wantErr error
	}{
		{"finished on playing", 100, PlaythroughDetails{StartedAt: &startedAt, FinishedAt: &finishedAt}, ErrInvalidPlaythroughDates},
		{"unknown platform", 100, PlaythroughDetails{PlatformIGDBID: &unknownPlatformID}, ErrPlatformNotFound},
		{"other game", 101, PlaythroughDetails{}, ErrPlaythroughNotFound},
		{"not in library", 999, PlaythroughDetails{}, ErrUserGameNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			addOwnedGame(t, store, 101)

			playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
			if err != nil {
				t.Fatalf("StartPlaythrough() failed: %v", err)
			}

			err = store.UpdatePlaythroughDetails(ctx, 1, tt.igdbID, playthrough.ID, tt.details)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdatePlaythroughDetails() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestDeletePlaythrough(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.DeletePlaythrough(ctx, 1, 100, playthrough.ID)
	if err != nil {
		t.Fatalf("DeletePlaythrough() failed: %v", err)
	}

	pts, err := store.queries.ListPlaythroughsForUserGameID(ctx, playthrough.UserGameID)
	if err != nil {
		t.Fatalf("ListPlaythroughsForUserGameID() failed: %v", err)
	}
	if len(pts) != 0 {
		t.Fatalf("len(pts) = %d, want 0", len(pts))
	}

	if got := getUserGame(t, store, 100).Status; got != GameStatusPlaying {
		t.Errorf("Status = %q, want %q", got, GameStatusPlaying)
	}
}

func TestDeletePlaythroughTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.DeletePlaythrough(ctx, 1, 100, playthrough.ID)
	if err != nil {
		t.Fatalf("DeletePlaythrough() failed: %v", err)
	}

	err = store.DeletePlaythrough(ctx, 1, 100, playthrough.ID)
	if err != nil {
		t.Errorf("second DeletePlaythrough() error = %v, want nil", err)
	}
}

func TestDeletePlaythroughOtherGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	xbox := newCatalogPlatform(11, "Xbox")

	err := store.AddToLibrary(ctx, 1, newCatalogGame(100, "Test Game", xbox), &xbox.IGDBID, time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
	err = store.AddToLibrary(ctx, 1, newCatalogGame(101, "Test Game 2", xbox), &xbox.IGDBID, time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	err = store.DeletePlaythrough(ctx, 1, 101, playthrough.ID)
	if err != nil {
		t.Errorf("DeletePlaythrough() error = %v, want nil", err)
	}

	got := onlyPlaythrough(t, getGame(t, store, 100))
	if got.Playthrough.ID != playthrough.ID {
		t.Errorf("Playthrough ID = %d, want %d", got.Playthrough.ID, playthrough.ID)
	}
}

func TestDeletePlaythroughNotInLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	err := store.DeletePlaythrough(ctx, 1, 100, 1)
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("DeletePlaythrough() error = %v, want %v", err, ErrUserGameNotFound)
	}
}

func TestDateOf(t *testing.T) {
	t.Parallel()
	plus2 := time.FixedZone("+02:00", 2*60*60)

	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{"afternoon UTC", time.Date(2026, 3, 15, 15, 30, 0, 0, time.UTC), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)},
		{"midnight UTC", time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)},
		{"late evening +02:00", time.Date(2026, 3, 15, 23, 30, 0, 0, plus2), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)},
		{"just after midnight +02:00", time.Date(2026, 3, 15, 0, 30, 0, 0, plus2), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dateOf(tt.in)
			if !got.Equal(tt.want) || got.Location() != time.UTC {
				t.Errorf("dateOf(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestFinishedAtFor(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		from PlaythroughOutcome
		to   PlaythroughOutcome
		want *time.Time
	}{
		{"playing to completed", PlaythroughOutcomePlaying, PlaythroughOutcomeCompleted, &now},
		{"playing to abandoned", PlaythroughOutcomePlaying, PlaythroughOutcomeAbandoned, &now},
		{"playing to retired", PlaythroughOutcomePlaying, PlaythroughOutcomeRetired, &now},
		{"completed to playing", PlaythroughOutcomeCompleted, PlaythroughOutcomePlaying, nil},
		{"abandoned to playing", PlaythroughOutcomeAbandoned, PlaythroughOutcomePlaying, nil},
		{"retired to playing", PlaythroughOutcomeRetired, PlaythroughOutcomePlaying, nil},
		{"completed to abandoned", PlaythroughOutcomeCompleted, PlaythroughOutcomeAbandoned, &current},
		{"abandoned to retired", PlaythroughOutcomeAbandoned, PlaythroughOutcomeRetired, &current},
		{"completed to completed", PlaythroughOutcomeCompleted, PlaythroughOutcomeCompleted, &current},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := finishedAtFor(tt.from, tt.to, &current, now)
			switch {
			case tt.want == nil && got != nil:
				t.Errorf("finishedAtFor() = %v, want nil", *got)
			case tt.want != nil && got == nil:
				t.Errorf("finishedAtFor() = nil, want %v", *tt.want)
			case tt.want != nil && !got.Equal(*tt.want):
				t.Errorf("finishedAtFor() = %v, want %v", *got, *tt.want)
			}
		})
	}
}

func TestStatusAfterOutcomeChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		from         PlaythroughOutcome
		to           PlaythroughOutcome
		status       GameStatus
		otherPlaying int64
		wantStatus   GameStatus
		wantChanged  bool
	}{
		{"playing to completed", PlaythroughOutcomePlaying, PlaythroughOutcomeCompleted, GameStatusPlaying, 0, GameStatusCompleted, true},
		{"playing to abandoned", PlaythroughOutcomePlaying, PlaythroughOutcomeAbandoned, GameStatusPlaying, 0, GameStatusAbandoned, true},
		{"playing to retired", PlaythroughOutcomePlaying, PlaythroughOutcomeRetired, GameStatusPlaying, 0, GameStatusRetired, true},
		{"end to end", PlaythroughOutcomeCompleted, PlaythroughOutcomeAbandoned, GameStatusPlaying, 0, GameStatusPlaying, false},
		{"end to playing", PlaythroughOutcomeCompleted, PlaythroughOutcomePlaying, GameStatusPlaying, 0, GameStatusPlaying, false},
		{"status shelved", PlaythroughOutcomePlaying, PlaythroughOutcomeCompleted, GameStatusShelved, 0, GameStatusShelved, false},
		{"one other playing", PlaythroughOutcomePlaying, PlaythroughOutcomeCompleted, GameStatusPlaying, 1, GameStatusPlaying, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotStatus, gotChanged := statusAfterOutcomeChange(tt.from, tt.to, tt.status, tt.otherPlaying)
			if gotStatus != tt.wantStatus || gotChanged != tt.wantChanged {
				t.Errorf("statusAfterOutcomeChange() = (%q, %v), want (%q, %v)", gotStatus, gotChanged, tt.wantStatus, tt.wantChanged)
			}
		})
	}
}

func TestValidPlaythroughDates(t *testing.T) {
	t.Parallel()
	day1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		outcome    PlaythroughOutcome
		startedAt  *time.Time
		finishedAt *time.Time
		want       bool
	}{
		{"playing with finished", PlaythroughOutcomePlaying, &day1, &day2, false},
		{"playing without finished", PlaythroughOutcomePlaying, &day1, nil, true},
		{"ended without date", PlaythroughOutcomeCompleted, &day1, nil, true},
		{"finished before started", PlaythroughOutcomeCompleted, &day2, &day1, false},
		{"same day", PlaythroughOutcomeCompleted, &day1, &day1, true},
		{"both nil", PlaythroughOutcomeCompleted, nil, nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validPlaythroughDates(tt.outcome, tt.startedAt, tt.finishedAt)
			if got != tt.want {
				t.Errorf("validPlaythroughDates() = %v, want %v", got, tt.want)
			}
		})
	}
}
