package migrate

import (
	"context"
	"database/sql"
	"fmt"

	// Register the "pgx" database/sql driver used by sql.Open below.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const DefaultDir = "db/migrations"

type Direction string

const (
	Up   Direction = "up"
	Down Direction = "down"
)

func Run(ctx context.Context, databaseURL, dir string, direction Direction) error {
	switch direction {
	case Up, Down:
	default:
		return fmt.Errorf("unknown migration direction %q", direction)
	}

	if dir == "" {
		dir = DefaultDir
	}

	pool, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database for migrations: %w", err)
	}
	defer pool.Close()

	if err := pool.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database for migrations: %w", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}

	switch direction {
	case Up:
		if err := goose.UpContext(ctx, pool, dir); err != nil {
			return fmt.Errorf("run migrations up: %w", err)
		}
	case Down:
		if err := goose.DownContext(ctx, pool, dir); err != nil {
			return fmt.Errorf("run migrations down: %w", err)
		}
	}
	return nil
}
