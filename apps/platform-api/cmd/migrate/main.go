package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/migrations"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("EVENT_DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "EVENT_DATABASE_URL is required")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err == nil {
		defer db.Close()
		_, err = db.ExecContext(ctx, migrations.Up000001)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "event database migration failed")
		os.Exit(1)
	}
	fmt.Println("event database migration 000001 applied")
}
