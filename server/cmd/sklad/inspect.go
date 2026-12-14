package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sklad/server/internal/store"
)

// inspectDB prints facts about a database file without changing it: the
// schema version it has and the one this binary supports, the active Admin
// accounts and the item count. sklad-stack restore-db uses it to refuse a
// database that would lock the Admin out or that this release cannot open.
func inspectDB(args []string, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: sklad inspect-db <path to sklad.db>")
	}
	path := args[0]
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return fmt.Errorf("%s: not a readable file", path)
	}
	// mode=ro and immutable=1: no journal, no WAL replay, no migration.
	dsn := "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?mode=ro&immutable=1"
	db, err := sql.Open(store.DriverName, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var schema int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&schema); err != nil {
		return fmt.Errorf("%s: not a Sklad database: %w", path, err)
	}
	rows, err := db.QueryContext(ctx, `SELECT username FROM users WHERE role = 'admin' AND active = 1 ORDER BY username`)
	if err != nil {
		return fmt.Errorf("%s: read users: %w", path, err)
	}
	var admins []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		admins = append(admins, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var items int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE archived = 0`).Scan(&items); err != nil {
		return fmt.Errorf("%s: read items: %w", path, err)
	}
	supported, err := store.SupportedSchemaVersion()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "schema_version=%d\nsupported_schema_version=%d\nadmins=%s\nitems=%d\n",
		schema, supported, strings.Join(admins, ","), items)
	return nil
}
