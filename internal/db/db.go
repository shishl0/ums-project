// Package db connects to PostgreSQL and creates the tables and the demo data.
package db

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schemaSQL string

//go:embed seed.sql
var seedSQL string

// DemoPassword is the password of every demo account.
const DemoPassword = "demo"

// Connect opens a connection pool and waits up to 30 seconds for the database,
// so the server can start together with the database container.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("database address: %w", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		err = pool.Ping(ctx)
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) {
			pool.Close()
			return nil, fmt.Errorf("the database cannot be reached: %w", err)
		}
		time.Sleep(time.Second)
	}
}

// IsEmpty tells whether the tables have not been created yet.
func IsEmpty(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var missing bool
	err := pool.QueryRow(ctx, `SELECT to_regclass('enrollment') IS NULL`).Scan(&missing)
	return missing, err
}

var (
	createTable = regexp.MustCompile(`(?ms)^CREATE TABLE (\w+) \((.*?)^\);`)
	// A column line starts with a lower-case name and a type; CHECK, UNIQUE and
	// the other constraints are written in capitals.
	columnLine = regexp.MustCompile(`(?m)^\s+([a-z_][a-z0-9_]*)\s+[A-Z]`)
)

// MissingTables lists the tables of schema.sql that the database does not have,
// and the columns ("grade.letter") its tables lack. A database made by an older
// version lacks them; the demo data is then loaded again, because there are no
// migrations.
func MissingTables(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	missing := []string{}
	for _, match := range createTable.FindAllStringSubmatch(schemaSQL, -1) {
		table := match[1]
		var have []string
		rows, err := pool.Query(ctx, `SELECT column_name::text FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1`, table)
		if err != nil {
			return nil, err
		}
		if have, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return nil, err
		}
		if len(have) == 0 {
			missing = append(missing, table)
			continue
		}
		for _, column := range columnLine.FindAllStringSubmatch(match[2], -1) {
			if !slices.Contains(have, column[1]) {
				missing = append(missing, table+"."+column[1])
			}
		}
	}
	return missing, nil
}

// Reset drops all tables, creates them again and loads the demo data. Tests pass
// bcrypt.MinCost to stay fast; the real server passes bcrypt.DefaultCost.
//
// It runs in one transaction, so other requests wait for it instead of meeting
// half-made tables. Sessions survive it for every account that exists again
// afterwards: the demo is shared, and one person pressing the reset button must
// not send everybody else back to the login page. Ended sessions survive too, so
// a browser that was signed out still learns why.
func Reset(ctx context.Context, pool *pgxpool.Pool, passwordCost int) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(DemoPassword), passwordCost)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var hasSessions, hasEnded bool
		err := tx.QueryRow(ctx, `SELECT to_regclass('session') IS NOT NULL, to_regclass('ended_session') IS NOT NULL`).
			Scan(&hasSessions, &hasEnded)
		if err != nil {
			return err
		}
		if hasSessions {
			if _, err := tx.Exec(ctx, `CREATE TEMP TABLE kept_session ON COMMIT DROP AS
				SELECT token_hash, login, expires_at FROM session WHERE expires_at > now()`); err != nil {
				return fmt.Errorf("keep sessions: %w", err)
			}
		}
		if hasEnded {
			if _, err := tx.Exec(ctx, `CREATE TEMP TABLE kept_ended_session ON COMMIT DROP AS
				SELECT token_hash, reason, expires_at FROM ended_session WHERE expires_at > now()`); err != nil {
				return fmt.Errorf("keep ended sessions: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, schemaSQL); err != nil {
			return fmt.Errorf("schema: %w", err)
		}
		if _, err := tx.Exec(ctx, seedSQL); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE user_account SET password_hash = $1`, string(hash)); err != nil {
			return err
		}
		if hasSessions {
			// One session per account (schema.sql). A database made before that rule
			// may have more; the newest one stays.
			if _, err := tx.Exec(ctx, `INSERT INTO session (token_hash, login, expires_at)
				SELECT DISTINCT ON (k.login) k.token_hash, k.login, k.expires_at FROM kept_session k
				JOIN user_account a ON a.login = k.login
				ORDER BY k.login, k.expires_at DESC`); err != nil {
				return fmt.Errorf("restore sessions: %w", err)
			}
		}
		if hasEnded {
			if _, err := tx.Exec(ctx, `INSERT INTO ended_session (token_hash, reason, expires_at)
				SELECT token_hash, reason, expires_at FROM kept_ended_session`); err != nil {
				return fmt.Errorf("restore ended sessions: %w", err)
			}
		}
		return nil
	})
}
