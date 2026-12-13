package management

import (
	"context"
	"database/sql"
	"errors"
)

func (d *DB) LookupPublic(ctx context.Context, user, project string) (string, Project, error) {
	var sub string
	var p Project
	e := d.conn.QueryRowContext(ctx, "SELECT a.subject,p.name,p.slug,p.local_url,p.revision FROM yr_accounts a JOIN yr_projects p ON a.subject=p.subject WHERE a.slug=$1 AND p.slug=$2", user, project).Scan(&sub, &p.Name, &p.Slug, &p.LocalURL, &p.Revision)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrMissing
	}
	return sub, p, e
}
func issueOAuth(ctx context.Context, tx *sql.Tx, g OAuthGrant, access, refresh string) error {
	var sub string
	if e := tx.QueryRowContext(ctx, "SELECT subject FROM yr_accounts WHERE subject=$1 FOR UPDATE", g.Subject).Scan(&sub); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, "DELETE FROM yr_oauth_grants WHERE subject=$1 AND expires_at<=now()", g.Subject); e != nil {
		return e
	}
	var n int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM yr_oauth_grants WHERE subject=$1", g.Subject).Scan(&n); e != nil {
		return e
	}
	if n >= 511 {
		return errors.New("OAuth grant quota reached")
	}
	var rev string
	if e := tx.QueryRowContext(ctx, "SELECT revision FROM yr_projects WHERE subject=$1 AND slug=$2 FOR SHARE", g.Subject, g.Project).Scan(&rev); e != nil || rev != g.Revision {
		return ErrConflict
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO yr_oauth_grants(token_hash,kind,subject,user_slug,project_slug,revision,client_id,expires_at) VALUES($1,'access',$3,$4,$5,$6,$7,now()+interval '10 minutes'),($2,'refresh',$3,$4,$5,$6,$7,now()+interval '30 days')", access, refresh, g.Subject, g.User, g.Project, g.Revision, g.Client)
	return e
}
func (d *DB) IssueOAuth(ctx context.Context, g OAuthGrant, access, refresh string) error {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = issueOAuth(ctx, tx, g, access, refresh); e != nil {
		return e
	}
	return tx.Commit()
}
func (d *DB) RotateOAuth(ctx context.Context, old string, g OAuthGrant, access, refresh string) error {
	tx, e := d.conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var sub string
	if e = tx.QueryRowContext(ctx, "SELECT subject FROM yr_accounts WHERE subject=$1 FOR UPDATE", g.Subject).Scan(&sub); e != nil {
		return e
	}
	var hash string
	e = tx.QueryRowContext(ctx, "DELETE FROM yr_oauth_grants WHERE token_hash=$1 AND kind='refresh' AND subject=$2 AND user_slug=$3 AND project_slug=$4 AND revision=$5 AND client_id=$6 AND expires_at>now() RETURNING token_hash", old, g.Subject, g.User, g.Project, g.Revision, g.Client).Scan(&hash)
	if e != nil {
		return e
	}
	if e = issueOAuth(ctx, tx, g, access, refresh); e != nil {
		return e
	}
	return tx.Commit()
}
func (d *DB) AccessOAuth(ctx context.Context, hash string) (OAuthGrant, error) {
	var g OAuthGrant
	e := d.conn.QueryRowContext(ctx, "SELECT subject,user_slug,project_slug,revision,client_id FROM yr_oauth_grants WHERE token_hash=$1 AND kind='access' AND expires_at>now()", hash).Scan(&g.Subject, &g.User, &g.Project, &g.Revision, &g.Client)
	return g, e
}
func (d *DB) RevokeOAuth(ctx context.Context, hash, client string) error {
	_, e := d.conn.ExecContext(ctx, "DELETE FROM yr_oauth_grants WHERE token_hash=$1 AND client_id=$2", hash, client)
	return e
}
