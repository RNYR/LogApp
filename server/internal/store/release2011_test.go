package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthChecksTheDataDirectory(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(context.Background(), Options{DBPath: filepath.Join(dir, "sklad.db"), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Health()(context.Background()); err != nil {
		t.Fatalf("healthy store reported: %v", err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".health_*")); len(leftovers) != 0 {
		t.Fatalf("probe files left behind: %v", leftovers)
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := st.Health()(context.Background()); err == nil {
		t.Fatal("a read-only data directory must be reported")
	}
}

func TestBackupRemovesStalePendingFilesAndReportsLatest(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(context.Background(), Options{DBPath: filepath.Join(dir, "sklad.db"), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !st.LatestBackupAt().IsZero() {
		t.Fatal("no backups yet")
	}
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(backups, "sklad_20260101_000000.000_1.pending")
	fresh := filepath.Join(backups, "sklad_20260101_000000.000_2.pending")
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := st.BackupDB(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale .pending file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("a recent .pending file (maybe a running backup) must be kept")
	}
	if time.Since(st.LatestBackupAt()) > time.Minute {
		t.Fatal("latest backup time not reported")
	}
}
