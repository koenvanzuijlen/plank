package database

import (
	"errors"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestInTx checks that inTx commits when fn succeeds, rolls back when fn fails, and releases the write lock in both
// cases.
func TestInTx(t *testing.T) {
	t.Parallel()
	errStop := errors.New("stop")

	tests := []struct {
		name        string
		fnErr       error
		wantUserErr error
	}{
		{name: "fn succeeds", fnErr: nil, wantUserErr: nil},
		{name: "fn fails", fnErr: errStop, wantUserErr: ErrUserNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			ctx := t.Context()

			err := store.inTx(ctx, func(q *dbgen.Queries) error {
				_, err := q.CreateUser(ctx, dbgen.CreateUserParams{Username: "anna", PasswordHash: "hash", Role: "user"})
				if err != nil {
					return err
				}
				return tt.fnErr
			})
			if !errors.Is(err, tt.fnErr) {
				t.Errorf("inTx() = %v, want %v", err, tt.fnErr)
			}

			_, _, err = store.GetUserByUsername(ctx, "anna")
			if !errors.Is(err, tt.wantUserErr) {
				t.Errorf("GetUserByUsername() error = %v, want %v", err, tt.wantUserErr)
			}

			// This write fails when the transaction still holds the write lock.
			if _, err := store.CreateUser(ctx, "ben", "hash", UserRoleUser); err != nil {
				t.Errorf("CreateUser() after inTx() error = %v, want nil", err)
			}
		})
	}
}
