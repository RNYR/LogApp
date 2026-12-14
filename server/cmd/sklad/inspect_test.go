package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sklad/server/internal/store"
)

func TestInspectDBReportsAdminsWithoutChangingTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sklad.db")
	st, err := store.Open(context.Background(), store.Options{DBPath: path, DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	now := "2026-12-14T00:00:00Z"
	for _, q := range []string{
		`INSERT INTO users (username, display_name, email, password_hash, role, must_change_password, active, created_at, updated_at) VALUES ('pekat','P','someone@pekatvision.com','x','admin',0,1,'` + now + `','` + now + `')`,
		`INSERT INTO users (username, display_name, email, password_hash, role, must_change_password, active, created_at, updated_at) VALUES ('old','O','','x','admin',0,0,'` + now + `','` + now + `')`,
	} {
		if _, err := st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	backup, err := st.BackupDB(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	before, _ := os.ReadFile(backup)

	var out bytes.Buffer
	if err := inspectDB([]string{backup}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	supported, _ := store.SupportedSchemaVersion()
	for _, want := range []string{"admins=pekat\n", "items=0\n", "supported_schema_version="} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if !strings.Contains(got, "schema_version=") || supported == 0 {
		t.Fatalf("schema versions missing: %q", got)
	}
	after, _ := os.ReadFile(backup)
	if !bytes.Equal(before, after) {
		t.Fatal("inspect-db changed the file")
	}
	if err := inspectDB([]string{filepath.Join(dir, "missing.db")}, &out); err == nil {
		t.Fatal("missing file accepted")
	}
	junk := filepath.Join(dir, "junk.db")
	_ = os.WriteFile(junk, []byte("not sqlite"), 0o600)
	if err := inspectDB([]string{junk}, &out); err == nil {
		t.Fatal("junk file accepted")
	}
}
