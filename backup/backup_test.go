package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A round copies every app's database while it's open and in WAL mode, plus its json files,
// and pruning keeps the newest rounds.
func TestRoundAndPrune(t *testing.T) {
	data, out := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(data, "site"), 0o700)
	live, err := sql.Open("sqlite", "file:"+filepath.Join(data, "site", "site.db")+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	live.Exec(`CREATE TABLE t (v TEXT)`)
	live.Exec(`INSERT INTO t VALUES ('kept')`) // still in the WAL, not yet in site.db
	os.WriteFile(filepath.Join(data, "site", "settings.json"), []byte(`{"A":"1"}`), 0o600)
	os.WriteFile(filepath.Join(data, "site", "site.db-wal.tmp"), []byte("junk"), 0o600)

	if health(out, time.Hour) != 1 {
		t.Error("healthy with no backups")
	}
	base := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Hour)
	for i := range 3 {
		if err := round(data, out, base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	prune(out, 2)
	got := rounds(out)
	if len(got) != 2 || got[0] != base.Add(time.Hour).Format(stamp) {
		t.Fatalf("rounds = %v", got)
	}
	copyDB, _ := sql.Open("sqlite", "file:"+filepath.Join(out, got[1], "site", "site.db")+"?mode=ro")
	defer copyDB.Close()
	var v string
	if err := copyDB.QueryRow(`SELECT v FROM t`).Scan(&v); err != nil || v != "kept" {
		t.Errorf("copy has %q, %v", v, err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, got[1], "site", "settings.json")); string(b) != `{"A":"1"}` {
		t.Errorf("settings = %s", b)
	}
	if _, err := os.Stat(filepath.Join(out, got[1], "site", "site.db-wal.tmp")); err == nil {
		t.Error("copied a file that isn't a database or settings")
	}
	if health(out, 3*time.Hour) != 0 || health(out, 30*time.Minute) != 1 {
		t.Error("health doesn't follow the newest round's age")
	}
}
