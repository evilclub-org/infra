// backup takes a consistent copy of every app's SQLite database, every BACKUP_EVERY, and keeps
// the last BACKUP_KEEP rounds. It uses VACUUM INTO, which is safe while the apps are writing.
//
//	/data/<app>/*.db  →  /backups/<YYYYMMDD-HHMMSS>/<app>/*.db  (plus each app's *.json settings)
//
// "backup -healthcheck" exits 1 when the last round is older than twice BACKUP_EVERY, so compose
// shows the container unhealthy and norway's self-check restarts it.
package main

import (
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const stamp = "20060102-150405"

func main() {
	data := env("DATA_DIR", "/data")
	out := env("BACKUP_DIR", "/backups")
	every, err := time.ParseDuration(env("BACKUP_EVERY", "1h"))
	if err != nil || every < time.Minute {
		log.Fatalf("BACKUP_EVERY %q: give a duration of at least 1m, like 1h", env("BACKUP_EVERY", ""))
	}
	keep, err := strconv.Atoi(env("BACKUP_KEEP", "48"))
	if err != nil || keep < 1 {
		log.Fatalf("BACKUP_KEEP %q: give a number of at least 1", env("BACKUP_KEEP", ""))
	}
	if len(os.Args) > 1 && strings.TrimLeft(os.Args[1], "-") == "healthcheck" {
		os.Exit(health(out, 2*every))
	}
	if len(os.Args) > 1 && os.Args[1] == "once" {
		if err := round(data, out, time.Now()); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Printf("backing up %s to %s every %s, keeping %d", data, out, every, keep)
	for {
		if err := round(data, out, time.Now()); err != nil {
			log.Printf("backup: %v", err)
		}
		if err := prune(out, keep); err != nil {
			log.Printf("prune: %v", err)
		}
		time.Sleep(every)
	}
}

// round copies every database (and small json files) under data into one new folder. The folder
// gets its final name only when everything is in, so a half-done round never counts.
func round(data, out string, now time.Time) error {
	tmp := filepath.Join(out, ".partial")
	os.RemoveAll(tmp)
	apps, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	n := 0
	for _, app := range apps {
		if !app.IsDir() {
			continue
		}
		dir := filepath.Join(data, app.Name())
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			name := f.Name()
			src, dst := filepath.Join(dir, name), filepath.Join(tmp, app.Name(), name)
			switch {
			case f.Type().IsRegular() && strings.HasSuffix(name, ".db"):
				if err := snapshot(src, dst); err != nil {
					return fmt.Errorf("%s: %w", src, err)
				}
				n++
			case f.Type().IsRegular() && strings.HasSuffix(name, ".json"):
				if err := copyFile(src, dst); err != nil {
					return fmt.Errorf("%s: %w", src, err)
				}
			}
		}
	}
	final := filepath.Join(out, now.UTC().Format(stamp))
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	log.Printf("backed up %d databases to %s", n, filepath.Base(final))
	return nil
}

func snapshot(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+src+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`VACUUM INTO ?`, dst)
	return err
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

// rounds lists finished rounds, oldest first.
func rounds(out string) []string {
	entries, _ := os.ReadDir(out)
	var list []string
	for _, e := range entries {
		if _, err := time.Parse(stamp, e.Name()); e.IsDir() && err == nil {
			list = append(list, e.Name())
		}
	}
	slices.Sort(list)
	return list
}

func prune(out string, keep int) error {
	list := rounds(out)
	for len(list) > keep {
		if err := os.RemoveAll(filepath.Join(out, list[0])); err != nil {
			return err
		}
		list = list[1:]
	}
	return nil
}

func health(out string, maxAge time.Duration) int {
	list := rounds(out)
	if len(list) == 0 {
		return 1
	}
	last, _ := time.Parse(stamp, list[len(list)-1])
	if time.Since(last) > maxAge {
		return 1
	}
	return 0
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
