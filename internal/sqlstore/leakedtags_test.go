package sqlstore

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

// Migration 00010 clears the extraction tag that leaked into extracted facts
// (#65): the retroactive job copied the metadata of the entry it repaired into
// the facts it created, so a repaired raw fallback tagged its own output as a
// raw fallback. A leaked row is identified by the combination that the write
// path never produces — "raw-fallback" TOGETHER with a source reference, since
// a piece that failed extraction has no reference.
func TestMigrationClearsLeakedExtractionTags(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := context.Background()

	if err := goose.DownTo(db.sql, "migrations", 9); err != nil { // back before 00010
		t.Fatalf("down: %v", err)
	}
	now := time.Now().UTC().Format(timeLayout)
	rows := map[string]string{
		// leaked: extracted fact carrying the fallback tag of its repaired parent
		"leaked": `{"extraction":"raw-fallback","capture":"auto","source_content_ref":"src_abc","kind":"rule"}`,
		// genuine raw fallback: no reference, the job still has to repair it
		"genuine": `{"extraction":"raw-fallback","capture":"auto"}`,
		// settled and untouched
		"settled": `{"extraction":"no-durable-facts"}`,
		// a normal extracted fact: reference, no tag
		"clean": `{"source_content_ref":"src_def","kind":"state"}`,
	}
	for id, md := range rows {
		if _, err := db.sql.ExecContext(ctx, `INSERT INTO entries (id, content, domain, domain_category, source, tags_json, metadata_json, created_at, updated_at)
			VALUES (?, 'x', 'code:m3m0s', 'code', 'manual', '[]', ?, ?, ?)`, id, md, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := goose.Up(db.sql, "migrations"); err != nil {
		t.Fatalf("up: %v", err)
	}

	for id, want := range map[string]map[string]string{
		"leaked":  {"source_content_ref": "src_abc", "kind": "rule"},
		"genuine": {"extraction": "raw-fallback", "capture": "auto"},
		"settled": {"extraction": "no-durable-facts"},
		"clean":   {"source_content_ref": "src_def", "kind": "state"},
	} {
		var raw string
		if err := db.sql.QueryRowContext(ctx, `SELECT metadata_json FROM entries WHERE id = ?`, id).Scan(&raw); err != nil {
			t.Fatalf("select %s: %v", id, err)
		}
		var got map[string]string
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatalf("metadata of %s is not JSON: %v", id, err)
		}
		if len(got) != len(want) {
			t.Fatalf("metadata of %s = %v, want %v", id, got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("metadata of %s = %v, want %v", id, got, want)
			}
		}
	}
}
