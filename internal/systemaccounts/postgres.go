package systemaccounts

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DSNEnvironment is deliberately separate from production storage configuration.
const DSNEnvironment = "SYSTEM_ACCOUNTS_DATABASE_URL"

// AuditRetentionDays bounds stored audit history by database time on each audit write.
const AuditRetentionDays = 90

//go:embed migration.sql
var migrationSQL string

//go:embed migration_v2.sql
var migrationV2SQL string

//go:embed migration_v3.sql
var migrationV3SQL string

// A transaction-scoped lock serializes security decisions across processes.
const accountLock int64 = 0x53595341434354

type PostgresRepository struct{ pool *pgxpool.Pool }

// OpenFromEnv connects and pings, but does not migrate or bootstrap accounts.
func OpenFromEnv(ctx context.Context) (*PostgresRepository, error) {
	dsn := strings.TrimSpace(os.Getenv(DSNEnvironment))
	if dsn == "" {
		return nil, fmt.Errorf("%s is required", DSNEnvironment)
	}
	return OpenPostgres(ctx, dsn)
}
func OpenPostgres(ctx context.Context, dsn string) (*PostgresRepository, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, ErrInvalidInput
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errors.New("system accounts: invalid PostgreSQL configuration")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("system accounts: PostgreSQL connection failed")
	}
	return &PostgresRepository{pool: pool}, nil
}

// NewPostgresRepository wraps an existing pool; Close will close that pool.
func NewPostgresRepository(pool *pgxpool.Pool) (*PostgresRepository, error) {
	if pool == nil {
		return nil, ErrInvalidInput
	}
	return &PostgresRepository{pool: pool}, nil
}

// Close closes the pool, including a pool supplied to NewPostgresRepository.
func (r *PostgresRepository) Close() { r.pool.Close() }

// Migrate applies versioned DDL atomically without altering unrelated tables.
func (r *PostgresRepository) Migrate(ctx context.Context) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS system_account_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		for i, migration := range []string{migrationSQL, migrationV2SQL, migrationV3SQL} {
			version := i + 1
			var applied bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM system_account_migrations WHERE version=$1)`, version).Scan(&applied); err != nil {
				return err
			}
			if applied {
				continue
			}
			if version == 2 {
				rows, err := tx.Query(ctx, `SELECT email FROM system_accounts`)
				if err != nil {
					return err
				}
				for rows.Next() {
					var email string
					if err := rows.Scan(&email); err != nil {
						rows.Close()
						return err
					}
					if _, err := NormalizeEmail(email); err != nil {
						rows.Close()
						return errors.New("account email reconciliation required before migration")
					}
				}
				rows.Close()
				if err := rows.Err(); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, migration); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO system_account_migrations(version) VALUES($1)`, version); err != nil {
				return err
			}
		}
		return nil
	})
}
func (r *PostgresRepository) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, accountLock); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return mapDatabaseError(err)
	}
	return mapDatabaseError(tx.Commit(ctx))
}
func (r *PostgresRepository) Transaction(ctx context.Context, fn func(Transaction) error) error {
	if fn == nil {
		return ErrInvalidInput
	}
	return r.withTx(ctx, func(tx pgx.Tx) error { return fn(&postgresTransaction{tx: tx}) })
}

// PruneExpiredSessions deletes expired sessions without recording token material.
func (r *PostgresRepository) PruneExpiredSessions(ctx context.Context) (int64, error) {
	var count int64
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM system_account_sessions WHERE expires_at <= now() OR idle_expires_at <= now()`)
		count = tag.RowsAffected()
		return err
	})
	return count, err
}
func mapDatabaseError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

type postgresTransaction struct{ tx pgx.Tx }

const accountColumns = `id::text,username,display_name,email,role,status,group_name,disabled,must_change_password,created_at,updated_at,password_hash`

func scanAccount(row pgx.Row) (Credentials, error) {
	var c Credentials
	err := row.Scan(&c.Account.ID, &c.Account.Username, &c.Account.DisplayName, &c.Account.Email, &c.Account.Role, &c.Account.Status, &c.Account.Group, &c.Account.Disabled, &c.Account.MustChangePassword, &c.Account.CreatedAt, &c.Account.UpdatedAt, &c.PasswordHash)
	return c, mapDatabaseError(err)
}
func validID(id string) bool { _, err := uuid.Parse(id); return err == nil }
func (t *postgresTransaction) AccountByID(ctx context.Context, id string) (Credentials, error) {
	if !validID(id) {
		return Credentials{}, ErrNotFound
	}
	return scanAccount(t.tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM system_accounts WHERE id=$1`, id))
}
func (t *postgresTransaction) AccountByUsername(ctx context.Context, username string) (Credentials, error) {
	return scanAccount(t.tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM system_accounts WHERE username=$1`, username))
}
func (t *postgresTransaction) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := t.tx.Query(ctx, `SELECT `+accountColumns+` FROM system_accounts ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]Account, 0)
	for rows.Next() {
		c, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, c.Account)
	}
	return accounts, rows.Err()
}
func accountArgs(c Credentials) []any {
	a := c.Account
	status := a.Status
	if status == "" {
		status = StatusActive
	}
	return []any{a.ID, a.Username, a.DisplayName, a.Email, a.Role, status, a.Group, a.SSOProvider, a.SSOSubject, a.Disabled, a.MustChangePassword, a.CreatedAt, a.UpdatedAt, c.PasswordHash}
}
func (t *postgresTransaction) InsertAccount(ctx context.Context, c Credentials) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO system_accounts(id,username,display_name,email,role,status,group_name,sso_provider,sso_subject,disabled,must_change_password,created_at,updated_at,password_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, accountArgs(c)...)
	return mapDatabaseError(err)
}
func (t *postgresTransaction) SaveAccount(ctx context.Context, c Credentials) error {
	tag, err := t.tx.Exec(ctx, `UPDATE system_accounts SET username=$2,display_name=$3,email=$4,role=$5,status=$6,group_name=$7,sso_provider=$8,sso_subject=$9,disabled=$10,must_change_password=$11,created_at=$12,updated_at=$13,password_hash=$14 WHERE id=$1`, accountArgs(c)...)
	if err != nil {
		return mapDatabaseError(err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
func (t *postgresTransaction) SessionByHash(ctx context.Context, hash []byte) (Session, error) {
	var session Session
	err := scanSession(t.tx.QueryRow(ctx, `SELECT `+sessionColumns+` FROM system_account_sessions WHERE token_hash=$1`, hash), &session)
	return session, mapDatabaseError(err)
}
func (t *postgresTransaction) InsertSession(ctx context.Context, session Session) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO system_account_sessions(token_hash,account_id,created_at,expires_at,id,last_seen_at,idle_expires_at,user_agent,ip) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, session.Hash, session.AccountID, session.CreatedAt, session.ExpiresAt, session.ID, session.LastSeenAt, session.IdleExpiresAt, session.UserAgent, session.IP)
	return mapDatabaseError(err)
}
func (t *postgresTransaction) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := t.tx.Exec(ctx, `DELETE FROM system_account_sessions WHERE token_hash=$1`, hash)
	return err
}
func (t *postgresTransaction) DeleteSessions(ctx context.Context, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `DELETE FROM system_account_sessions WHERE account_id=$1`, id)
	return err
}
func (t *postgresTransaction) AppendAudit(ctx context.Context, event AuditEvent) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO system_account_audit(actor_id,target_id,action,created_at) VALUES(NULLIF($1,'')::uuid,NULLIF($2,'')::uuid,$3,$4)`, event.ActorID, event.TargetID, event.Action, event.CreatedAt)
	if err != nil {
		return err
	}
	// The created-at index restricts cleanup to expired rows; deletion rolls back with the event.
	_, err = t.tx.Exec(ctx, `DELETE FROM system_account_audit WHERE created_at < CURRENT_TIMESTAMP - make_interval(days => $1)`, AuditRetentionDays)
	return err
}
func (t *postgresTransaction) Audit(ctx context.Context, limit int) ([]AuditEvent, error) {
	rows, err := t.tx.Query(ctx, `SELECT id,COALESCE(actor_id::text,''),COALESCE(target_id::text,''),action,created_at FROM system_account_audit ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]AuditEvent, 0)
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.ActorID, &e.TargetID, &e.Action, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
