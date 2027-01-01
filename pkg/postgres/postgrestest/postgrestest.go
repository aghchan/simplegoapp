// Package postgrestest gives a test outside pkg/postgres a database of its own,
// and a Service whose calls it can fail or stall. It is for tests only.
package postgrestest

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/internal/testdb"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// New returns a Service on a new, empty database, dropped when t ends. The
// caller migrates its own models. It skips t when Postgres is not running, and
// fails it under REQUIRE_POSTGRES=1.
func New(t testing.TB, log logger.Logger) postgres.Service {
	t.Helper()
	testdb.Require(t)

	admin := openAdmin(t)
	name := randomName(t)
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatalf("creating the test database: %v", err)
	}
	t.Cleanup(func() {
		// FORCE, because a Service has no Close: its pool still holds
		// connections, and a plain DROP DATABASE refuses while one is open.
		if err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)").Error; err != nil {
			t.Errorf("dropping the test database: %v", err)
		}
	})

	return postgres.NewService(testdb.Config(name), log)
}

// openAdmin connects to the server's shared database, which is used only to
// create and drop the others.
func openAdmin(t testing.TB) *gorm.DB {
	t.Helper()

	config := testdb.Config("simplegoapp_test")
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s",
		config["postgres_user"],
		config["postgres_password"],
		config["postgres_host"],
		config["postgres_port"],
		config["postgres_database"],
	)
	// a logger of its own, so that log holds only the Service's lines
	admin, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("connecting to create a test database: %v", err)
	}
	t.Cleanup(func() {
		if pool, err := admin.DB(); err == nil {
			pool.Close()
		}
	})

	return admin
}

func randomName(t testing.TB) string {
	t.Helper()

	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatalf("naming the test database: %v", err)
	}

	return "sgatest_" + hex.EncodeToString(random[:])
}
