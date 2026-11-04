package systemaccounts

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func (t *postgresTransaction) AccountByEmail(ctx context.Context, email string) (Credentials, error) {
	return scanAccount(t.tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM system_accounts WHERE email=$1`, email))
}

const sessionColumns = `id::text,token_hash,account_id::text,created_at,expires_at,last_seen_at,idle_expires_at,user_agent,ip`

func scanSession(row pgx.Row, session *Session) error {
	return mapDatabaseError(row.Scan(&session.ID, &session.Hash, &session.AccountID, &session.CreatedAt, &session.ExpiresAt, &session.LastSeenAt, &session.IdleExpiresAt, &session.UserAgent, &session.IP))
}
func (t *postgresTransaction) Sessions(ctx context.Context, id string) ([]Session, error) {
	if !validID(id) {
		return nil, ErrNotFound
	}
	rows, err := t.tx.Query(ctx, `SELECT `+sessionColumns+` FROM system_account_sessions WHERE account_id=$1 ORDER BY created_at DESC,id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Session{}
	for rows.Next() {
		var session Session
		if err := scanSession(rows, &session); err != nil {
			return nil, err
		}
		result = append(result, session)
	}
	return result, rows.Err()
}
func (t *postgresTransaction) SaveSession(ctx context.Context, session Session) error {
	tag, err := t.tx.Exec(ctx, `UPDATE system_account_sessions SET last_seen_at=$2,idle_expires_at=$3,expires_at=$4 WHERE token_hash=$1`, session.Hash, session.LastSeenAt, session.IdleExpiresAt, session.ExpiresAt)
	if err != nil {
		return mapDatabaseError(err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
