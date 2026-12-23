// Package testdb opens an explicitly selected, migrated integration database.
package testdb

import (
	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"os"
	"testing"
)

func Open(t *testing.T) *db.Store {
	t.Helper()
	url := os.Getenv("GARAGE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set GARAGE_TEST_DATABASE_URL to a disposable migrated database")
	}
	store, err := db.Open(t.Context(), config.Database{URL: url, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	return store
}
