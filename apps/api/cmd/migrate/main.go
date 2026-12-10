// Command migrate applies apps/api/internal/db/migrations against POSTGRES_URL.
//
// It wraps the golang-migrate library instead of using its stock command:
// that command picks its database drivers with build tags, which `go tool`
// can't pass, and depending on it would pull every optional driver
// (mongodb, cassandra, ...) into go.sum. This one imports just the postgres
// and file drivers.
//
// Usage, from apps/api:
//
//	go tool migrate up
//	go tool migrate down [n]
//	go tool migrate force <version>
//	go tool migrate version
//
// `up` also adopts a database the old Prisma-based app migrated; see
// adoptPrismaDatabase.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

const (
	migrationsDir  = "internal/db/migrations"
	migrationsPath = "file://" + migrationsDir
)

func main() {
	if len(os.Args) < 2 {
		usageAndExit()
	}

	// Same env loading as cmd/api: apps/api/.env, if present.
	_ = godotenv.Load(".env")

	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		log.Fatal("POSTGRES_URL is not set")
	}
	dsn, err := db.NormalizeDSN(dsn)
	if err != nil {
		log.Fatalf("normalize POSTGRES_URL: %v", err)
	}
	dsn, err = defaultSSLMode(dsn)
	if err != nil {
		log.Fatalf("normalize POSTGRES_URL: %v", err)
	}

	migrator, err := migrate.New(migrationsPath, dsn)
	if err != nil {
		log.Fatalf("init migrate: %v", err)
	}
	defer migrator.Close()

	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "up":
		if err = adoptPrismaDatabase(context.Background(), migrator, dsn); err != nil {
			log.Fatal(err)
		}
		err = migrator.Up()
	case "down":
		steps := 1
		if len(args) > 0 {
			steps, err = strconv.Atoi(args[0])
			if err != nil {
				log.Fatalf("invalid step count %q: %v", args[0], err)
			}
		}
		err = migrator.Steps(-steps)
	case "force":
		if len(args) != 1 {
			usageAndExit()
		}
		version, convErr := strconv.Atoi(args[0])
		if convErr != nil {
			log.Fatalf("invalid version %q: %v", args[0], convErr)
		}
		err = migrator.Force(version)
	case "version":
		version, dirty, vErr := migrator.Version()
		if vErr != nil {
			err = vErr
			break
		}
		fmt.Printf("%d (dirty=%v)\n", version, dirty)
	default:
		usageAndExit()
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatal(err)
	}
}

// defaultSSLMode fills in sslmode=prefer when the DSN doesn't set one.
// That is pgx's default, which the server uses; migrate's postgres driver
// (lib/pq) defaults to "require" instead, which fails against a local
// Postgres without SSL.
func defaultSSLMode(dsn string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if q.Get("sslmode") == "" {
		q.Set("sslmode", "prefer")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func usageAndExit() {
	fmt.Fprintln(os.Stderr, "usage: go tool migrate up|down [n]|force <version>|version")
	os.Exit(2)
}
