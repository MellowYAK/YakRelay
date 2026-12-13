package management

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/origin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"strings"
	"time"
)

type DB struct{ conn *sql.DB }

func Open(dsn string) (*DB, error) {
	c, e := pgx.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid database configuration")
	}
	// Only dedicated local PostgreSQL is supported by this private development API.
	if c.Host != "127.0.0.1" && c.Host != "::1" {
		return nil, errors.New("database must be local loopback")
	}
	if len(c.Fallbacks) > 0 {
		return nil, errors.New("database fallback hosts are not permitted")
	}
	db := stdlib.OpenDB(*c)
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(15 * time.Minute)
	return &DB{db}, nil
}
func (d *DB) Close() { d.conn.Close() }
func (d *DB) Migrate(ctx context.Context) error {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, q := range []string{
		"CREATE TABLE IF NOT EXISTS yr_accounts (subject text PRIMARY KEY, slug text NOT NULL UNIQUE, name text NOT NULL, created_at timestamptz NOT NULL DEFAULT now())",
		"CREATE TABLE IF NOT EXISTS yr_projects (subject text NOT NULL REFERENCES yr_accounts(subject), slug text NOT NULL, name text NOT NULL, local_url text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(subject,slug))",
		"ALTER TABLE yr_projects ADD COLUMN IF NOT EXISTS revision text NOT NULL DEFAULT replace(gen_random_uuid()::text,'-','')",
		"CREATE TABLE IF NOT EXISTS yr_oauth_grants (token_hash text PRIMARY KEY, kind text NOT NULL, subject text NOT NULL REFERENCES yr_accounts(subject), user_slug text NOT NULL, project_slug text NOT NULL, revision text NOT NULL, client_id text NOT NULL, expires_at timestamptz NOT NULL)",
		"CREATE INDEX IF NOT EXISTS yr_oauth_grants_subject_idx ON yr_oauth_grants(subject)",
	} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (d *DB) Provision(ctx context.Context, sub, name string) error {
	id := lowerName(name)
	if sub == "" || len(sub) > 255 || !ValidSlug(id) {
		return errors.New("invalid identity or slug")
	}
	_, e := d.conn.ExecContext(ctx, "INSERT INTO yr_accounts(subject,slug,name) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", sub, id, name)
	if e != nil {
		return e
	}
	u, e := d.User(ctx, sub)
	if e != nil || u.Slug != id {
		return ErrConflict
	}
	return nil
}
func lowerName(s string) string {
	out := []byte(s)
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + 32
		}
	}
	return string(out)
}
func (d *DB) User(ctx context.Context, sub string) (User, error) {
	var u User
	e := d.conn.QueryRowContext(ctx, "SELECT slug,name FROM yr_accounts WHERE subject=$1", sub).Scan(&u.Slug, &u.Name)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrMissing
	}
	return u, e
}
func (d *DB) List(ctx context.Context, sub string) ([]Project, error) {
	rows, e := d.conn.QueryContext(ctx, "SELECT name,slug,local_url,revision FROM yr_projects WHERE subject=$1 ORDER BY slug LIMIT 129", sub)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var p []Project
	for rows.Next() {
		var x Project
		if e = rows.Scan(&x.Name, &x.Slug, &x.LocalURL, &x.Revision); e != nil {
			return nil, e
		}
		p = append(p, x)
	}
	return p, rows.Err()
}
func (d *DB) Add(ctx context.Context, sub string, p Project) (Project, error) {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return Project{}, e
	}
	defer tx.Rollback()
	var dummy string
	if e = tx.QueryRowContext(ctx, "SELECT subject FROM yr_accounts WHERE subject=$1 FOR UPDATE", sub).Scan(&dummy); e != nil {
		return Project{}, e
	}
	var old Project
	e = tx.QueryRowContext(ctx, "SELECT name,slug,local_url,revision FROM yr_projects WHERE subject=$1 AND slug=$2", sub, p.Slug).Scan(&old.Name, &old.Slug, &old.LocalURL, &old.Revision)
	if e == nil {
		if old.LocalURL != p.LocalURL {
			return Project{}, ErrConflict
		}
		return old, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return Project{}, e
	}
	var count int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM yr_projects WHERE subject=$1", sub).Scan(&count); e != nil {
		return Project{}, e
	}
	if count >= 128 {
		return Project{}, fmt.Errorf("project quota reached")
	}
	if e = tx.QueryRowContext(ctx, "INSERT INTO yr_projects(subject,slug,name,local_url) VALUES($1,$2,$3,$4) RETURNING revision", sub, p.Slug, p.Name, p.LocalURL).Scan(&p.Revision); e != nil {
		return Project{}, e
	}
	return p, tx.Commit()
}

// Rebind is an explicit operator compare-and-set on an existing reservation.
// It does not change a local adapter, launch a service, or publish an endpoint.
func (d *DB) Rebind(ctx context.Context, subject, project, expected, replacement string) error {
	if subject == "" || len(subject) > 255 || !ValidSlug(project) {
		return ErrConflict
	}
	for _, raw := range []string{expected, replacement} {
		v, e := origin.Parse(raw)
		if e != nil || v.URL != raw || !strings.HasPrefix(raw, "http://") {
			return fmt.Errorf("invalid canonical loopback origin")
		}
	}
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var current string
	if e = tx.QueryRowContext(ctx, "SELECT local_url FROM yr_projects WHERE subject=$1 AND slug=$2 FOR UPDATE", subject, project).Scan(&current); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return ErrMissing
		}
		return e
	}
	if current == replacement {
		return tx.Commit()
	}
	if current != expected {
		return ErrConflict
	}
	if _, e = tx.ExecContext(ctx, "UPDATE yr_projects SET local_url=$1,revision=replace(gen_random_uuid()::text,'-','') WHERE subject=$2 AND slug=$3", replacement, subject, project); e != nil {
		return e
	}
	return tx.Commit()
}
