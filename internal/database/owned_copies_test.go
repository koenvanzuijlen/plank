package database

import (
	"errors"
	"testing"
	"time"
)

// TestAddOwnedCopy checks that an add stores the copy, and that a second add counts as success.
func TestAddOwnedCopy(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupGameOnPCAndPS4(t, store)

	for i := range 2 {
		if err := store.AddOwnedCopy(t.Context(), 1, 100, 48); err != nil {
			t.Errorf("AddOwnedCopy() call %d error = %v, want nil", i+1, err)
		}
	}

	assertPlatformIDs(t, getGame(t, store, 100).OwnedPlatforms, 6, 48)
}

// setupGameOnPCAndPS4 puts game 100 in user 1's library owned on PC, released on PC (6) and PS4 (48) only.
func setupGameOnPCAndPS4(t *testing.T, store *Store) {
	t.Helper()
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	if err := store.AddToLibrary(t.Context(), 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
}

func TestAddOwnedCopyErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		igdbID         int64
		platformIGDBID int64
		wantErr        error
	}{
		{"wishlisted", 500, 6, ErrUserGameNotFound},
		{"platform of another game", 100, 130, ErrPlatformNotForGame},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			setupGameOnPCAndPS4(t, store)
			wishlisted := newCatalogGame(500, "Wishlisted Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(130, "Switch"))
			if err := store.AddToWishlist(ctx, 1, wishlisted, time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.AddOwnedCopy(ctx, 1, tt.igdbID, tt.platformIGDBID)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("AddOwnedCopy() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRemoveOwnedCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)
	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}
	pc := int64(6)
	playthrough, err := store.StartPlaythrough(ctx, 1, 100, &pc, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	if err := store.RemoveOwnedCopy(ctx, 1, 100, 6); err != nil {
		t.Fatalf("RemoveOwnedCopy(PC) failed: %v", err)
	}

	details := getGame(t, store, 100)
	assertPlatformIDs(t, details.OwnedPlatforms, 48)
	if _, ok := details.CopyDLCs[6]; ok {
		t.Errorf("CopyDLCs has key 6, want none")
	}
	got := onlyPlaythrough(t, details)
	if got.Playthrough.ID != playthrough.ID {
		t.Errorf("Playthrough ID = %d, want %d", got.Playthrough.ID, playthrough.ID)
	}
	if name := got.PlatformName; name == nil || *name != "PC" {
		t.Errorf("Playthrough PlatformName = %v, want %q", derefOrNil(name), "PC")
	}

	if err := store.RemoveOwnedCopy(ctx, 1, 100, 48); err != nil {
		t.Fatalf("RemoveOwnedCopy(PS4) failed: %v", err)
	}

	details = getGame(t, store, 100)
	if !details.InLibrary {
		t.Fatal("InLibrary = false, want true")
	}
	assertPlatformIDs(t, details.OwnedPlatforms)
	if details.Status != GameStatusPlaying {
		t.Errorf("Status = %q, want %q", details.Status, GameStatusPlaying)
	}
}
