package database

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// date returns a pointer to midnight UTC of the given day, the form of a stored playthrough date.
func date(y int, m time.Month, d int) *time.Time {
	return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

// addDatedPlaythrough adds a playthrough with the given name, outcome and dates to the user game. It writes the rows
// directly, so the dates can be in any year. It fails the test if a query fails.
func addDatedPlaythrough(
	t *testing.T,
	store *Store,
	userGameID int64,
	name string,
	outcome PlaythroughOutcome,
	startedAt, finishedAt *time.Time,
) {
	t.Helper()
	ctx := t.Context()
	playthrough, err := store.queries.CreatePlaythrough(ctx, dbgen.CreatePlaythroughParams{
		UserGameID: userGameID,
		Name:       &name,
		StartedAt:  startedAt,
	})
	if err != nil {
		t.Fatalf("CreatePlaythrough(%q) failed: %v", name, err)
	}
	if outcome == PlaythroughOutcomePlaying {
		return
	}
	err = store.queries.UpdatePlaythroughOutcome(ctx, dbgen.UpdatePlaythroughOutcomeParams{
		Outcome:    string(outcome),
		FinishedAt: finishedAt,
		ID:         playthrough.ID,
	})
	if err != nil {
		t.Fatalf("UpdatePlaythroughOutcome(%q) failed: %v", name, err)
	}
}

// addOtherUserGame creates the user "other" and adds the game with igdbID to the library of that user. It returns the
// ID of the user game. It fails the test if a step fails.
func addOtherUserGame(t *testing.T, store *Store, igdbID int64) int64 {
	t.Helper()
	ctx := t.Context()
	other, err := store.CreateUser(ctx, "other", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}
	platform := newPlatformParams(11, "Xbox")
	game := CatalogGame{Game: newGameParams(igdbID, "Other Game")}
	if err := store.AddToLibrary(ctx, game, &platform, other.ID, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(%d) failed: %v", igdbID, err)
	}
	overview, err := store.GetGame(ctx, other.ID, igdbID)
	if err != nil || overview.UserGame == nil {
		t.Fatalf("GetGame(%d) = %v, %v, want a user game", igdbID, overview.UserGame, err)
	}
	return overview.UserGame.ID
}

// TestListPlaythroughsInYear checks which playthroughs ListPlaythroughsInYear returns for 2026, for each combination
// of start date, finish date and outcome, and that it leaves out the playthroughs of another user.
func TestListPlaythroughsInYear(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	userGameID := getUserGame(t, store, 100).ID

	tests := []struct {
		name       string
		outcome    PlaythroughOutcome
		startedAt  *time.Time
		finishedAt *time.Time
		in2026     bool
	}{
		{"finished in the year", PlaythroughOutcomeCompleted, date(2026, 3, 1), date(2026, 4, 1), true},
		{"started before, finished in the year", PlaythroughOutcomeCompleted, date(2025, 11, 10), date(2026, 1, 15), true},
		{"started in the year, finished after", PlaythroughOutcomeCompleted, date(2026, 12, 20), date(2027, 1, 5), true},
		{"spans the whole year", PlaythroughOutcomeRetired, date(2025, 6, 1), date(2027, 2, 1), true},
		{"first and last day", PlaythroughOutcomeCompleted, date(2026, 1, 1), date(2026, 12, 31), true},
		{"finished on the last day before", PlaythroughOutcomeCompleted, date(2025, 1, 1), date(2025, 12, 31), false},
		{"started on the first day after", PlaythroughOutcomeCompleted, date(2027, 1, 1), date(2027, 1, 10), false},
		{"playing since an earlier year", PlaythroughOutcomePlaying, date(2024, 5, 1), nil, true},
		{"playing from a later year", PlaythroughOutcomePlaying, date(2027, 2, 1), nil, false},
		{"start only, in the year", PlaythroughOutcomeRetired, date(2026, 5, 1), nil, true},
		{"start only, earlier year", PlaythroughOutcomeRetired, date(2025, 5, 1), nil, false},
		{"finish only, in the year", PlaythroughOutcomeCompleted, nil, date(2026, 2, 2), true},
		{"finish only, earlier year", PlaythroughOutcomeCompleted, nil, date(2025, 2, 2), false},
		{"no dates", PlaythroughOutcomeCompleted, nil, nil, false},
	}
	want := []string{}
	for _, tt := range tests {
		addDatedPlaythrough(t, store, userGameID, tt.name, tt.outcome, tt.startedAt, tt.finishedAt)
		if tt.in2026 {
			want = append(want, tt.name)
		}
	}

	otherUserGameID := addOtherUserGame(t, store, 101)
	addDatedPlaythrough(t, store, otherUserGameID, "other user", PlaythroughOutcomeCompleted, date(2026, 3, 1), date(2026, 4, 1))

	rows, err := store.ListPlaythroughsInYear(ctx, 1, 2026)
	if err != nil {
		t.Fatalf("ListPlaythroughsInYear() failed: %v", err)
	}
	got := itemNames(rows, func(row dbgen.ListPlaythroughsInPeriodRow) string { return *row.Playthrough.Name })
	if !slices.Equal(got, want) {
		t.Errorf("ListPlaythroughsInYear() names = %q, want %q", got, want)
	}
}

// TestListCompletionDates checks that ListCompletionDates returns only the finish dates of completed playthroughs of
// the user, earliest first. The later playthrough is added first, so the order comes from the query.
func TestListCompletionDates(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	userGameID := getUserGame(t, store, 100).ID

	playthroughs := []struct {
		name       string
		outcome    PlaythroughOutcome
		startedAt  *time.Time
		finishedAt *time.Time
	}{
		{"later", PlaythroughOutcomeCompleted, date(2026, 3, 1), date(2026, 4, 1)},
		{"earlier", PlaythroughOutcomeCompleted, date(2025, 2, 1), date(2025, 3, 1)},
		{"no finish", PlaythroughOutcomeCompleted, date(2025, 1, 1), nil},
		{"retired", PlaythroughOutcomeRetired, date(2025, 1, 1), date(2025, 6, 1)},
		{"playing", PlaythroughOutcomePlaying, date(2026, 1, 1), nil},
	}
	for _, p := range playthroughs {
		addDatedPlaythrough(t, store, userGameID, p.name, p.outcome, p.startedAt, p.finishedAt)
	}
	otherUserGameID := addOtherUserGame(t, store, 101)
	addDatedPlaythrough(t, store, otherUserGameID, "other user", PlaythroughOutcomeCompleted, date(2026, 1, 1), date(2026, 2, 1))

	got, err := store.ListCompletionDates(t.Context(), 1)
	if err != nil {
		t.Fatalf("ListCompletionDates() failed: %v", err)
	}
	want := []time.Time{*date(2025, 3, 1), *date(2026, 4, 1)}
	if !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("ListCompletionDates() = %v, want %v", got, want)
	}
}

// TestCountGamesAdded checks that CountGamesAdded counts the library and wishlist games of the user that were added in
// the period, and that it compares a period in another time zone correctly.
func TestCountGamesAdded(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	other, err := store.CreateUser(ctx, "other", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}

	platform := newPlatformParams(11, "Xbox")
	added := []struct {
		igdbID   int64
		userID   int64
		addedAt  time.Time
		wishlist bool
	}{
		{200, 1, time.Date(2025, 12, 31, 23, 30, 0, 0, time.UTC), false},
		{201, 1, time.Date(2025, 12, 31, 23, 45, 0, 0, time.UTC), false},
		{202, 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), false},
		{203, 1, time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC), true},
		{204, 1, time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), false},
		{205, other.ID, time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC), false},
	}
	for _, a := range added {
		game := CatalogGame{Game: newGameParams(a.igdbID, "Test Game")}
		if a.wishlist {
			err = store.AddToWishlist(ctx, game, a.userID, a.addedAt)
		} else {
			err = store.AddToLibrary(ctx, game, &platform, a.userID, a.addedAt)
		}
		if err != nil {
			t.Fatalf("add game %d failed: %v", a.igdbID, err)
		}
	}

	amsterdam, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("LoadLocation() failed: %v", err)
	}
	tests := []struct {
		name string
		from time.Time
		to   time.Time
		want int64
	}{
		{"UTC year", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), 3},
		{"Amsterdam year", time.Date(2026, 1, 1, 0, 0, 0, 0, amsterdam), time.Date(2027, 1, 1, 0, 0, 0, 0, amsterdam), 4},
		{"empty period", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.CountGamesAdded(ctx, 1, tt.from, tt.to)
			if err != nil {
				t.Fatalf("CountGamesAdded() failed: %v", err)
			}
			if got != tt.want {
				t.Errorf("CountGamesAdded() = %d, want %d", got, tt.want)
			}
		})
	}
}
