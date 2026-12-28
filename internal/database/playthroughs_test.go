package database

import (
	"errors"
	"slices"
	"testing"
	"time"
)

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

func TestStartPlaythroughErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		igdbID         int64
		platformIGDBID *int64
		wantErr        error
	}{
		{"not in library", 999, nil, ErrUserGameNotFound},
		{"wishlisted", 500, nil, ErrUserGameNotFound},
		{"unknown platform", 100, new(int64(999)), ErrPlatformNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			_, err := store.StartPlaythrough(ctx, 1, tt.igdbID, tt.platformIGDBID, nil, time.Now().UTC())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("StartPlaythrough() error = %v, want %v", err, tt.wantErr)
			}
		})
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

// TestSetPlaythroughOutcome checks the finish date of a playthrough and the status of its game after one or two changes
// of the outcome. The playthrough starts on 1 January. The first change is on 2 January and the second on 3 January.
// The test sets the status of the game before each change, because the user can also change it between two changes.
func TestSetPlaythroughOutcome(t *testing.T) {
	t.Parallel()
	const (
		playing   = PlaythroughOutcomePlaying
		completed = PlaythroughOutcomeCompleted
		shelved   = PlaythroughOutcomeShelved
		abandoned = PlaythroughOutcomeAbandoned
		retired   = PlaythroughOutcomeRetired
	)

	tests := []struct {
		name           string
		otherPlaying   bool       // whether the game has a second playthrough in progress
		status         GameStatus // before each change
		outcomes       []PlaythroughOutcome
		wantFinishedAt *time.Time
		wantStatus     GameStatus
	}{
		{"completed", false, "playing", []PlaythroughOutcome{completed}, date(2026, 1, 2), "completed"},
		{"shelved", false, "playing", []PlaythroughOutcome{shelved}, date(2026, 1, 2), "shelved"},
		{"abandoned", false, "playing", []PlaythroughOutcome{abandoned}, date(2026, 1, 2), "abandoned"},
		{"retired", false, "playing", []PlaythroughOutcome{retired}, date(2026, 1, 2), "retired"},
		{
			"completed, then abandoned", false, "playing",
			[]PlaythroughOutcome{completed, abandoned}, date(2026, 1, 2), "playing",
		},
		{"completed twice", false, "playing", []PlaythroughOutcome{completed, completed}, date(2026, 1, 2), "playing"},
		{"completed, then playing", false, "playing", []PlaythroughOutcome{completed, playing}, nil, "playing"},
		{"shelved, then playing", false, "shelved", []PlaythroughOutcome{shelved, playing}, nil, "playing"},
		{
			"shelved, then playing, game is completed", false, "completed",
			[]PlaythroughOutcome{shelved, playing}, nil, "completed",
		},
		{
			"completed, then playing, game is shelved", false, "shelved",
			[]PlaythroughOutcome{completed, playing}, nil, "shelved",
		},
		{
			"shelved, then completed, game is shelved", false, "shelved",
			[]PlaythroughOutcome{shelved, completed}, date(2026, 1, 2), "shelved",
		},
		{"other playthrough in progress", true, "playing", []PlaythroughOutcome{completed}, date(2026, 1, 2), "playing"},
		{"game is shelved", false, "shelved", []PlaythroughOutcome{completed}, date(2026, 1, 2), "shelved"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, *date(2026, 1, 1))
			if err != nil {
				t.Fatalf("StartPlaythrough() failed: %v", err)
			}
			// A playthrough of another game has no effect in any row.
			addOwnedGame(t, store, 101)
			if _, err := store.StartPlaythrough(ctx, 1, 101, nil, nil, *date(2026, 1, 1)); err != nil {
				t.Fatalf("StartPlaythrough(101) failed: %v", err)
			}
			if tt.otherPlaying {
				if _, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, *date(2026, 1, 1)); err != nil {
					t.Fatalf("StartPlaythrough(other) failed: %v", err)
				}
			}

			for i, outcome := range tt.outcomes {
				if err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: tt.status}); err != nil {
					t.Fatalf("UpdateGameDetails(%q) failed: %v", tt.status, err)
				}
				changedAt := time.Date(2026, 1, 2+i, 3, 4, 5, 0, time.UTC)
				if err := store.SetPlaythroughOutcome(ctx, 1, 100, playthrough.ID, outcome, changedAt); err != nil {
					t.Fatalf("SetPlaythroughOutcome(%q) failed: %v", outcome, err)
				}
			}

			details := getGame(t, store, 100)
			i := slices.IndexFunc(details.Playthroughs, func(p PlaythroughEntry) bool {
				return p.Playthrough.ID == playthrough.ID
			})
			if i == -1 {
				t.Fatalf("playthrough %d not found", playthrough.ID)
			}
			got := details.Playthroughs[i].Playthrough
			if want := string(tt.outcomes[len(tt.outcomes)-1]); got.Outcome != want {
				t.Errorf("Outcome = %q, want %q", got.Outcome, want)
			}
			if !equalTimePtr(got.FinishedAt, tt.wantFinishedAt) {
				t.Errorf("FinishedAt = %v, want %v", derefOrNil(got.FinishedAt), derefOrNil(tt.wantFinishedAt))
			}
			if details.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", details.Status, tt.wantStatus)
			}
		})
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

// TestUpdatePlaythroughDetails checks that an update stores all fields, and that an update with empty details clears
// them.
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

	err = store.UpdatePlaythroughDetails(ctx, 1, 100, playthrough.ID, PlaythroughDetails{})
	if err != nil {
		t.Fatalf("UpdatePlaythroughDetails() with empty details failed: %v", err)
	}

	cleared := onlyPlaythrough(t, getGame(t, store, 100)).Playthrough
	if cleared.Name != nil {
		t.Errorf("cleared Name = %v, want nil", *cleared.Name)
	}
	if cleared.PlatformID != nil {
		t.Errorf("cleared PlatformID = %v, want nil", *cleared.PlatformID)
	}
	if cleared.StartedAt != nil {
		t.Errorf("cleared StartedAt = %v, want nil", *cleared.StartedAt)
	}
	if cleared.FinishedAt != nil {
		t.Errorf("cleared FinishedAt = %v, want nil", *cleared.FinishedAt)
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

// TestDeletePlaythrough checks that a delete removes the playthrough and keeps the status of the game, and that a
// second delete counts as success.
func TestDeletePlaythrough(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	playthrough, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	for i := range 2 {
		if err := store.DeletePlaythrough(ctx, 1, 100, playthrough.ID); err != nil {
			t.Errorf("DeletePlaythrough() call %d error = %v, want nil", i+1, err)
		}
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

func TestDateOf(t *testing.T) {
	t.Parallel()
	plus2 := time.FixedZone("+02:00", 2*60*60)

	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{"afternoon UTC", time.Date(2026, 3, 15, 15, 30, 0, 0, time.UTC), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)},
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
