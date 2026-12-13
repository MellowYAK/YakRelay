package management

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

func lockAccount(ctx context.Context, tx *sql.Tx, sub string) error {
	var id string
	e := tx.QueryRowContext(ctx, "SELECT subject FROM yr_accounts WHERE subject=$1 FOR UPDATE", sub).Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return ErrMissing
	}
	return e
}
func (d *DB) Edit(ctx context.Context, sub, slug, revision string, p Project) (Project, error) {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return Project{}, e
	}
	defer tx.Rollback()
	if e = lockAccount(ctx, tx, sub); e != nil {
		return Project{}, e
	}
	var old Project
	e = tx.QueryRowContext(ctx, "SELECT name,slug,local_url,revision FROM yr_projects WHERE subject=$1 AND slug=$2 FOR UPDATE", sub, slug).Scan(&old.Name, &old.Slug, &old.LocalURL, &old.Revision)
	if errors.Is(e, sql.ErrNoRows) {
		return Project{}, ErrMissing
	}
	if e != nil {
		return Project{}, e
	}
	if old.Revision != revision {
		return Project{}, ErrConflict
	}
	// Display-only rename preserves the route approval. A changed binding
	// always rotates the generation, even when switching back to a prior URL.
	e = tx.QueryRowContext(ctx, "UPDATE yr_projects SET name=$1,slug=$2,local_url=$3,revision=CASE WHEN slug=$2 AND local_url=$3 THEN revision ELSE replace(gen_random_uuid()::text,'-','') END WHERE subject=$4 AND slug=$5 RETURNING revision", p.Name, p.Slug, p.LocalURL, sub, slug).Scan(&p.Revision)
	var pe *pgconn.PgError
	if errors.As(e, &pe) && pe.Code == "23505" {
		return Project{}, ErrConflict
	}
	if e != nil {
		return Project{}, e
	}
	return p, tx.Commit()
}
func (d *DB) Delete(ctx context.Context, sub, slug, revision string) error {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockAccount(ctx, tx, sub); e != nil {
		return e
	}
	var current string
	e = tx.QueryRowContext(ctx, "SELECT revision FROM yr_projects WHERE subject=$1 AND slug=$2 FOR UPDATE", sub, slug).Scan(&current)
	if errors.Is(e, sql.ErrNoRows) {
		return ErrMissing
	}
	if e != nil {
		return e
	}
	if current != revision {
		return ErrConflict
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM yr_projects WHERE subject=$1 AND slug=$2", sub, slug); e != nil {
		return e
	}
	return tx.Commit()
}
