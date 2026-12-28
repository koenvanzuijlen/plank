package database

import (
	"errors"
	"testing"
	"time"
)

// TestCompleteSetup checks that setup works once and that a second setup does not create a user. The User that
// CompleteSetup returns has no theme. The stored user has the default theme.
func TestCompleteSetup(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	want := User{ID: 1, Username: "koen", Role: "admin"}
	wantStored := User{ID: 1, Username: "koen", Role: "admin", Theme: "system"}

	user, err := store.CompleteSetup(ctx, "koen", "hash")
	if err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}
	if user != want {
		t.Errorf("CompleteSetup() = %v, want %v", user, want)
	}

	found, hash, err := store.GetUserByUsername(ctx, "koen")
	if err != nil {
		t.Fatalf("GetUserByUsername() failed: %v", err)
	}
	if found != wantStored {
		t.Errorf("GetUserByUsername() user = %v, want %v", found, wantStored)
	}
	if hash != "hash" {
		t.Errorf("GetUserByUsername() hash = %q, want %q", hash, "hash")
	}

	_, err = store.CompleteSetup(ctx, "other", "hash2")
	if !errors.Is(err, ErrSetupDone) {
		t.Errorf("second CompleteSetup() error = %v, want %v", err, ErrSetupDone)
	}

	_, _, err = store.GetUserByUsername(ctx, "other")
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("GetUserByUsername(other) error = %v, want %v", err, ErrUserNotFound)
	}
}

func TestCompleteSetupKeepsLibrary(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()

	err := store.AddToLibrary(ctx, 1, newCatalogGame(100, "Test Game"), nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
	if _, err := store.CompleteSetup(ctx, "koen", "hash"); err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}

	entries, err := store.ListLibrary(ctx, 1)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ListLibrary() length = %d, want %d", len(entries), 1)
	}
	if entries[0].Game.IgdbID != 100 {
		t.Errorf("ListLibrary() IGDB ID = %d, want %d", entries[0].Game.IgdbID, 100)
	}
}

// TestCreateUser checks which users can be created. The rows run in order on one store.
func TestCreateUser(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	if _, err := store.CompleteSetup(ctx, "koen", "hash"); err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}

	tests := []struct {
		name     string
		username string
		role     UserRole
		wantErr  error
	}{
		{name: "user", username: "anna", role: "user", wantErr: nil},
		{name: "admin", username: "bram", role: "admin", wantErr: nil},
		{name: "taken", username: "koen", role: "user", wantErr: ErrUsernameTaken},
		{name: "invalid role", username: "carl", role: "owner", wantErr: ErrInvalidUserRole},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			created, err := store.CreateUser(ctx, tt.username, "hash2", tt.role)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CreateUser() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}

			found, hash, err := store.GetUserByUsername(ctx, tt.username)
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			if found != created {
				t.Errorf("GetUserByUsername() user = %v, want %v", found, created)
			}
			if found.Role != tt.role {
				t.Errorf("GetUserByUsername() role = %q, want %q", found.Role, tt.role)
			}
			if hash != "hash2" {
				t.Errorf("GetUserByUsername() hash = %q, want %q", hash, "hash2")
			}
		})
	}
}

// TestRenameUser checks which renames succeed, and that the user has the new username then. The own username counts as
// success.
func TestRenameUser(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		userID   int64
		username string
		wantErr  error
	}{
		{name: "new name", userID: 1, username: "koen2", wantErr: nil},
		{name: "same name", userID: 1, username: "koen", wantErr: nil},
		{name: "taken", userID: 1, username: "anna", wantErr: ErrUsernameTaken},
		{name: "unknown user", userID: 99, username: "nobody", wantErr: ErrUserNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTwoUserStore(t)

			err := store.RenameUser(ctx, tt.userID, tt.username)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RenameUser() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}

			user, _, err := store.GetUserByUsername(ctx, tt.username)
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			if user.ID != tt.userID {
				t.Errorf("GetUserByUsername() ID = %d, want %d", user.ID, tt.userID)
			}
		})
	}
}

// TestChangePassword checks that a password change stores the new hash and deletes only the other sessions of
// the user.
func TestChangePassword(t *testing.T) {
	t.Parallel()
	store := newTwoUserStore(t)
	ctx := t.Context()
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	sessions := []struct {
		userID    int64
		tokenHash string
	}{
		{userID: 1, tokenHash: "keep"},
		{userID: 1, tokenHash: "other"},
		{userID: 2, tokenHash: "anna"},
	}
	for _, s := range sessions {
		if _, err := store.CreateSession(ctx, s.userID, s.tokenHash, t0); err != nil {
			t.Fatalf("CreateSession(%q) failed: %v", s.tokenHash, err)
		}
	}

	if err := store.ChangePassword(ctx, 1, "new-hash", "keep"); err != nil {
		t.Fatalf("ChangePassword() failed: %v", err)
	}

	hash, err := store.GetPasswordHash(ctx, 1)
	if err != nil {
		t.Fatalf("GetPasswordHash() failed: %v", err)
	}
	if hash != "new-hash" {
		t.Errorf("GetPasswordHash() = %q, want %q", hash, "new-hash")
	}

	tests := []struct {
		tokenHash string
		wantErr   error
	}{
		{tokenHash: "keep", wantErr: nil},
		{tokenHash: "other", wantErr: ErrSessionNotFound},
		{tokenHash: "anna", wantErr: nil},
	}
	for _, tt := range tests {
		t.Run(tt.tokenHash, func(t *testing.T) {
			_, err := store.GetSession(ctx, tt.tokenHash, t0.Add(time.Hour))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetSession(%q) error = %v, want %v", tt.tokenHash, err, tt.wantErr)
			}
		})
	}
}

func TestSetUserRole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		userID  int64
		role    UserRole
		wantErr error
	}{
		{name: "make admin", userID: 2, role: "admin", wantErr: nil},
		{name: "same role", userID: 2, role: "user", wantErr: nil},
		{name: "invalid", userID: 2, role: "owner", wantErr: ErrInvalidUserRole},
		{name: "unknown", userID: 99, role: "user", wantErr: ErrUserNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTwoUserStore(t)
			ctx := t.Context()

			err := store.SetUserRole(ctx, tt.userID, tt.role)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetUserRole() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}

			user, _, err := store.GetUserByUsername(ctx, "anna")
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			if user.Role != tt.role {
				t.Errorf("GetUserByUsername() role = %q, want %q", user.Role, tt.role)
			}
		})
	}
}

// TestDeleteUser checks that a delete removes all data of the user and keeps the data of the other users and the
// catalog. SQLite can give the ID of a deleted user to a new user, so data that stays would go to that user.
func TestDeleteUser(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	now := time.Now().UTC()
	if _, err := store.CompleteSetup(ctx, "koen", "hash"); err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}
	anna, err := store.CreateUser(ctx, "anna", "hash2", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(11, "Xbox"))
	err = store.AddToLibrary(ctx, anna.ID, game, new(int64(11)), now)
	if err != nil {
		t.Fatalf("AddToLibrary(anna) failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, newCatalogGame(100, "Test Game"), nil, now); err != nil {
		t.Fatalf("AddToLibrary(koen) failed: %v", err)
	}
	if _, err := store.StartPlaythrough(ctx, anna.ID, 100, nil, nil, now); err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}
	if _, err := store.CreateSession(ctx, anna.ID, "anna-token", now); err != nil {
		t.Fatalf("CreateSession() failed: %v", err)
	}
	list := createGameList(t, store, anna.ID, "RPGs")
	addToGameList(t, store, anna.ID, list.ID, newCatalogGame(100, "Test Game"), now)

	if err := store.DeleteUser(ctx, anna.ID); err != nil {
		t.Fatalf("DeleteUser() failed: %v", err)
	}

	tests := []struct {
		query string
		want  int
	}{
		{query: "SELECT COUNT(*) FROM users WHERE username = 'anna'", want: 0},
		{query: "SELECT COUNT(*) FROM user_games", want: 1},
		{query: "SELECT COUNT(*) FROM owned_copies", want: 0},
		{query: "SELECT COUNT(*) FROM playthroughs", want: 0},
		{query: "SELECT COUNT(*) FROM sessions", want: 0},
		{query: "SELECT COUNT(*) FROM game_lists", want: 0},
		{query: "SELECT COUNT(*) FROM game_list_items", want: 0},
		{query: "SELECT COUNT(*) FROM games WHERE igdb_id = 100", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			var got int
			if err := store.db.QueryRowContext(ctx, tt.query).Scan(&got); err != nil {
				t.Fatalf("QueryRowContext() failed: %v", err)
			}
			if got != tt.want {
				t.Errorf("%s = %d, want %d", tt.query, got, tt.want)
			}
		})
	}

	if err := store.DeleteUser(ctx, anna.ID); err != nil {
		t.Errorf("second DeleteUser() error = %v, want nil", err)
	}
}
