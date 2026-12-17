package database_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"kept/internal/platform/database"
)

func TestLegacyDBMoved(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", database.DSN(p))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if !database.LegacyDB(p) {
		t.Fatal("old schema must be detected as legacy")
	}
	nd, err := database.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	nd.Close()
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatal("backup was not created")
	}
	if database.LegacyDB(p) {
		t.Fatal("new DB is still legacy")
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.db")
	for i := 0; i < 2; i++ {
		db, err := database.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestOpenCreatesFolder(t *testing.T) {
	p := filepath.Join(t.TempDir(), "data", "nested", "t.db")
	db, err := database.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := os.Stat(p); err != nil {
		t.Fatal("database file was not created in the new folder")
	}
}
