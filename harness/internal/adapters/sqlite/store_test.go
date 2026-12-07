package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

// I01-S1: an unfamiliar migration must not be silently mixed with this binary's schema.
func TestOpenRejectsUnknownMigrationEvenWithSameCount(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE schema_migrations SET version='999_future.sql' WHERE version='001_intake.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err == nil {
		reopened.Close()
		t.Fatal("unknown schema accepted because migration count matched")
	}
}
