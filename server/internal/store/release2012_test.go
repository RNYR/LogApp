package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneLogsKeepsRecentRows(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(context.Background(), Options{DBPath: filepath.Join(dir, "sklad.db"), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := time.Now().UTC().Add(-200 * 24 * time.Hour).Format(time.RFC3339)
	recent := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	for _, at := range []string{old, recent} {
		if _, err := st.DB().Exec(`INSERT INTO scan_events (asset_tag, result, created_at) VALUES ('PV-001', 'unknown', ?)`, at); err != nil {
			t.Fatal(err)
		}
	}
	n, err := st.PruneLogs(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("pruned %d, err %v", n, err)
	}
	var left int
	_ = st.DB().QueryRow(`SELECT COUNT(*) FROM scan_events`).Scan(&left)
	if left != 1 {
		t.Fatalf("%d rows left", left)
	}
}
