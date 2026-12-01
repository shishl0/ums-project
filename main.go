// The University Management System server: the JSON API and the front-end.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"projectums/internal/api"
	"projectums/internal/db"
	"projectums/web"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	addr := flag.String("addr", env("ADDR", ":8090"), "address to listen on")
	databaseURL := flag.String("db", env("DATABASE_URL", "postgres://ums:ums@127.0.0.1:5435/project_ums?sslmode=disable"), "PostgreSQL address")
	reset := flag.Bool("reset", false, "drop all tables and load the demo data again")
	demo := flag.Bool("demo", env("UMS_DEMO", "1") != "0", "show demo accounts and allow the reset button")
	wspDir := flag.String("wsp", env("UMS_WSP_DIR", "data/wsp"), "folder with data from WSP, loaded together with the demo data")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, *databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	empty, err := db.IsEmpty(ctx, pool)
	if err != nil {
		log.Fatal(err)
	}
	missing, err := db.MissingTables(ctx, pool)
	if err != nil {
		log.Fatal(err)
	}
	if !empty && len(missing) > 0 {
		log.Printf("the database is from an older version, it has no %s", strings.Join(missing, ", "))
		empty = true
	}
	loadWsp := func(ctx context.Context) error {
		report, err := api.ImportWspFolder(ctx, pool, *wspDir, bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if report.Found {
			log.Printf("loaded from WSP: %d courses, %d lessons, %d instructors, %d students, %d news, %d translations, %d skipped",
				report.Courses, report.Lessons, report.Instructors, report.Students, report.News, report.Translations, report.Skipped)
		}
		return nil
	}
	if empty || *reset {
		log.Print("loading the demo data")
		if err := db.Reset(ctx, pool, bcrypt.DefaultCost); err != nil {
			log.Fatal(err)
		}
		if err := loadWsp(ctx); err != nil {
			log.Fatal(err)
		}
	}

	server := &http.Server{
		Addr: *addr,
		Handler: api.New(pool, api.Options{Web: web.Files, Demo: *demo,
			PasswordCost: bcrypt.DefaultCost, AfterReset: loadWsp}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()

	log.Printf("UMS is running on http://localhost%s", *addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
