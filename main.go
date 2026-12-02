package main

import (
	"database/sql"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.ddl
var schema string

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	path := flag.String("db", "", "optional SQLite file for persisting the demo")
	flag.Parse()

	db, err := openInventory(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: routes(db), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Juju inventory is available at http://%s", listener.Addr())
	log.Fatal(server.Serve(listener))
}

func openInventory(path string) (*sql.DB, error) {
	dsn := "file::memory:"
	if path != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		dsn = (&url.URL{Scheme: "file", Path: abs}).String()
	}
	db, err := sql.Open("sqlite3", dsn+"?_foreign_keys=on&_busy_timeout=5000&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := initialize(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func initialize(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var tables int
	if err := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name NOT GLOB 'sqlite_*'").Scan(&tables); err != nil {
		return err
	}
	if tables == 0 {
		if _, err := tx.Exec(schema); err != nil {
			return fmt.Errorf("initializing inventory from schema.ddl: %w", err)
		}
	} else if _, err := tx.Exec("SELECT uuid FROM demo_entity LIMIT 0"); err != nil {
		return fmt.Errorf("opening the demo inventory (use an empty database to seed it): %w", err)
	}
	return tx.Commit()
}
