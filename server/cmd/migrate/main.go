package main

import (
	"errors"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	// Prefer DIRECT_DATABASE_URL if provided. Otherwise, for Neon pooler URLs
	// strip "-pooler" because transaction poolers reject lib/pq prepared statements.
	if direct := strings.TrimSpace(os.Getenv("DIRECT_DATABASE_URL")); direct != "" {
		databaseURL = direct
	} else {
		databaseURL = toDirectNeonURL(databaseURL)
	}

	m, err := migrate.New(
		"file://migrations",
		databaseURL,
	)
	if err != nil {
		log.Fatal(err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatal(err)
	}

	log.Println("Migrations applied successfully")
}

func toDirectNeonURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	host := u.Hostname()
	if strings.Contains(host, "neon.tech") && strings.Contains(host, "-pooler.") {
		directHost := strings.Replace(host, "-pooler.", ".", 1)
		if port := u.Port(); port != "" {
			u.Host = directHost + ":" + port
		} else {
			u.Host = directHost
		}
		log.Printf("Using direct Neon endpoint %s for migrations", directHost)
		return u.String()
	}
	return raw
}
