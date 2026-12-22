package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// Store is the application's access to the database. Get one from Open.
type Store struct {
	db      *sql.DB
	queries *dbgen.Queries
}

// newStore creates a new Store from the given database connection.
func newStore(db *sql.DB) *Store {
	return &Store{
		db:      db,
		queries: dbgen.New(db),
	}
}

// inTx runs fn in one transaction. It commits when fn returns nil and rolls back when fn returns an error. fn uses
// only q: a write on s.queries waits for the write lock of the transaction and fails. Returns the error of fn
// unchanged.
func (s *Store) inTx(ctx context.Context, fn func(q *dbgen.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(dbgen.New(tx)); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}
