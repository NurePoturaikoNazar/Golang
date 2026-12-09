package main

import (
	"database/sql"
	"embed"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed sql/schema.sql sql/seed.sql
var sqlFS embed.FS

var db *sql.DB
var templates = map[string]*template.Template{}

func main() {
	addr := flag.String("addr", ":8181", "адреса сервера")
	dbFile := flag.String("db", "lombard.db", "файл бази даних")
	reset := flag.Bool("reset", false, "перестворити БД з початковими даними")
	flag.Parse()

	if *reset {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(*dbFile + suffix)
		}
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", *dbFile)
	var err error
	db, err = sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}
	if err := ensureSchema(); err != nil {
		log.Fatal(err)
	}
	if err := loadTemplates(); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	registerRoutes(mux)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("Ломбард запущено: http://localhost%s\n", *addr)
	log.Fatal(srv.ListenAndServe())
}

func ensureSchema() error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='categories'").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	schema, err := sqlFS.ReadFile("sql/schema.sql")
	if err != nil {
		return err
	}
	seed, err := sqlFS.ReadFile("sql/seed.sql")
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(string(schema)); err != nil {
		return err
	}
	if _, err := tx.Exec(string(seed)); err != nil {
		return err
	}
	return tx.Commit()
}

func loadTemplates() error {
	pages, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		return err
	}
	for _, p := range pages {
		if p == "templates/layout.html" {
			continue
		}
		t, err := template.ParseFS(templateFS, "templates/layout.html", p)
		if err != nil {
			return err
		}
		templates[strings.TrimPrefix(p, "templates/")] = t
	}
	return nil
}
