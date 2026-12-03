package api

import (
	"context"
	"slices"
	"testing"

	"projectums/internal/db"
)

// A database made by an older version lacks the newest tables. The server finds
// them at start and loads the demo data again, so nobody has to press reset.
func TestMissingTablesFindsTablesOfANewerSchema(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	missing, err := db.MissingTables(ctx, s.pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("a fresh database misses %v", missing)
	}
	if _, err := s.pool.Exec(ctx, `DROP TABLE med_appointment`); err != nil {
		t.Fatal(err)
	}
	missing, err = db.MissingTables(ctx, s.pool)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(missing, []string{"med_appointment"}) {
		t.Errorf("missing %v, want [med_appointment]", missing)
	}

	// A table of an older version lacks the newest columns.
	if _, err := s.pool.Exec(ctx, `ALTER TABLE grade DROP COLUMN letter`); err != nil {
		t.Fatal(err)
	}
	missing, err = db.MissingTables(ctx, s.pool)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(missing, []string{"grade.letter", "med_appointment"}) {
		t.Errorf("missing %v, want [grade.letter med_appointment]", missing)
	}
}
