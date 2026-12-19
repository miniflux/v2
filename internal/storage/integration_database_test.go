// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"database/sql"
	"fmt"
	"os"
	"testing"

	"miniflux.app/v2/internal/crypto"
	"miniflux.app/v2/internal/database"
)

const skipIntegrationTestsMessage = `Set TEST_DATABASE_URL to a PostgreSQL database to run the storage integration tests`

// testDatabaseURL is the database migrated by TestMain, or empty when TEST_DATABASE_URL is not set.
var testDatabaseURL string

func TestMain(m *testing.M) {
	if databaseURL := os.Getenv("TEST_DATABASE_URL"); databaseURL != "" {
		if err := migrateDatabase(databaseURL); err != nil {
			fmt.Fprintf(os.Stderr, "Unable to migrate the integration test database: %v\n", err)
			os.Exit(1)
		}
		testDatabaseURL = databaseURL
	}

	os.Exit(m.Run())
}

func migrateDatabase(databaseURL string) error {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	return database.Migrate(db)
}

// openTestDatabase connects to the database migrated by TestMain, or skips the test when TEST_DATABASE_URL is not set.
func openTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	if testDatabaseURL == "" {
		t.Skip(skipIntegrationTestsMessage)
	}

	db, err := sql.Open("postgres", testDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// createTestUser creates a user, removed when the test ends, and returns its ID.
func createTestUser(t *testing.T, db *sql.DB) int64 {
	t.Helper()

	var userID int64
	username := "storage_test_user_" + crypto.GenerateRandomStringHex(10)
	if err := db.QueryRow(`INSERT INTO users (username) VALUES ($1) RETURNING id`, username).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id=$1`, userID); err != nil {
			t.Errorf(`Unable to remove user %d: %v`, userID, err)
		}
	})
	return userID
}

// createTestFeed creates a user with a feed, removed with the user when the test ends, and returns their IDs.
func createTestFeed(t *testing.T, db *sql.DB) (userID, feedID int64) {
	t.Helper()

	userID = createTestUser(t, db)

	var categoryID int64
	if err := db.QueryRow(`INSERT INTO categories (user_id, title) VALUES ($1, 'Test') RETURNING id`, userID).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}

	err := db.QueryRow(
		`INSERT INTO feeds (user_id, category_id, title, feed_url, site_url) VALUES ($1, $2, 'Test', 'https://example.org/feed.xml', 'https://example.org/') RETURNING id`,
		userID, categoryID,
	).Scan(&feedID)
	if err != nil {
		t.Fatal(err)
	}
	return userID, feedID
}
