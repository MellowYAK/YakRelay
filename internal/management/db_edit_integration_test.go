package management

import (
	"context"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"testing"
	"time"
)

// Run ONLY against a new, disposable, dedicated loopback PostgreSQL database.
// The test never connects to the deployed account database by default.
func TestProjectEditsPostgres(t *testing.T) {
	dsn := os.Getenv("YAKRELAY_CRUD_TEST_DSN")
	if dsn == "" {
		t.Skip("disposable PostgreSQL test DSN not supplied")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil || !strings.HasPrefix(cfg.Database, "yakrelay_crud_test_") {
		t.Fatal("dedicated disposable test database required")
	}
	db, e := Open(dsn)
	if e != nil {
		t.Fatal("database open failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var a, p bool
	if e = db.conn.QueryRowContext(ctx, "SELECT to_regclass('yr_accounts') IS NOT NULL,to_regclass('yr_projects') IS NOT NULL").Scan(&a, &p); e != nil || a || p {
		t.Fatal("empty disposable database required")
	}
	for _, q := range []string{
		"CREATE TABLE yr_accounts(subject text PRIMARY KEY, slug text NOT NULL UNIQUE, name text NOT NULL, created_at timestamptz NOT NULL DEFAULT now())",
		"CREATE TABLE yr_projects(subject text NOT NULL REFERENCES yr_accounts(subject),slug text NOT NULL,name text NOT NULL,local_url text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(subject,slug))",
		"INSERT INTO yr_accounts(subject,slug,name) VALUES('fixture-owner','owner','Owner'),('fixture-other','other','Other')",
		"INSERT INTO yr_projects(subject,slug,name,local_url) VALUES('fixture-owner','examplemcp','ExampleMCP','http://127.0.0.1:8766/mcp')",
	} {
		if _, e = db.conn.ExecContext(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	list, e := db.List(ctx, "fixture-owner")
	if e != nil || len(list) != 1 || !ValidRevision(list[0].Revision) || list[0].Name != "ExampleMCP" {
		t.Fatal("migration did not preserve legacy row", e)
	}
	old := list[0]
	if e = db.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	list, e = db.List(ctx, "fixture-owner")
	if e != nil || len(list) != 1 || list[0].Revision != old.Revision {
		t.Fatal("repeat migration changed revision")
	}
	p1 := old
	p1.Name = "Renamed"
	got, e := db.Edit(ctx, "fixture-owner", old.Slug, old.Revision, p1)
	if e != nil || got.Revision != old.Revision || got.Name != "Renamed" {
		t.Fatal("display edit", e)
	}
	if _, e = db.Edit(ctx, "fixture-other", old.Slug, old.Revision, p1); e != ErrMissing {
		t.Fatal("cross-owner edit", e)
	}
	p1.LocalURL = "http://127.0.0.1:8767/mcp"
	got, e = db.Edit(ctx, "fixture-owner", old.Slug, old.Revision, p1)
	if e != nil || !ValidRevision(got.Revision) || got.Revision == old.Revision {
		t.Fatal("binding change", e)
	}
	if e = db.Delete(ctx, "fixture-owner", got.Slug, old.Revision); e != ErrConflict {
		t.Fatal("stale delete", e)
	}
	if e = db.Delete(ctx, "fixture-owner", got.Slug, got.Revision); e != nil {
		t.Fatal(e)
	}
	fresh, e := db.Add(ctx, "fixture-owner", p1)
	if e != nil || fresh.Revision == got.Revision || fresh.Revision == old.Revision || !ValidRevision(fresh.Revision) {
		t.Fatal("recreated slug reused approval", e)
	}
}
