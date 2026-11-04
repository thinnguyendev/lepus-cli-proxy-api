package systemaccounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPopulatedV1IdentityUpgrade(t *testing.T) {
	for _, test := range []struct {
		name        string
		emails      []string
		wantFailure bool
	}{
		{name: "valid", emails: []string{" Legacy@Example.com ", "OTHER@example.com"}},
		{name: "missing", emails: []string{" Legacy@Example.com ", ""}, wantFailure: true},
		{name: "duplicate canonical", emails: []string{" Legacy@Example.com ", "legacy@example.com"}, wantFailure: true},
		{name: "invalid", emails: []string{" Legacy@Example.com ", "not-an-email"}, wantFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := integrationRepository(t)
			ctx := context.Background()
			if _, err := repo.pool.Exec(ctx, migrationSQL); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.pool.Exec(ctx, `CREATE TABLE system_account_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now()); INSERT INTO system_account_migrations(version) VALUES(1)`); err != nil {
				t.Fatal(err)
			}
			ids := []string{uuid.NewString(), uuid.NewString()}
			for i, email := range test.emails {
				if _, err := repo.pool.Exec(ctx, `INSERT INTO system_accounts(id,username,email,role,password_hash,created_at,updated_at) VALUES($1,$2,$3,'admin','preserved-hash',now(),now())`, ids[i], "legacy"+string(rune('a'+i)), email); err != nil {
					t.Fatal(err)
				}
				if _, err := repo.pool.Exec(ctx, `INSERT INTO system_account_sessions(token_hash,account_id,created_at,expires_at) VALUES($1,$2,now(),now()+interval '1 day')`, append(make([]byte, 31), byte(i)), ids[i]); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := repo.pool.Exec(ctx, `INSERT INTO system_account_audit(action,created_at) VALUES('legacy.audit',now())`); err != nil {
				t.Fatal(err)
			}
			err := repo.Migrate(ctx)
			if (err != nil) != test.wantFailure {
				t.Fatalf("migration error=%v", err)
			}
			var versions, sessions, audit int
			if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM system_account_migrations`).Scan(&versions); err != nil {
				t.Fatal(err)
			}
			if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM system_account_sessions`).Scan(&sessions); err != nil {
				t.Fatal(err)
			}
			if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM system_account_audit`).Scan(&audit); err != nil || audit != 1 {
				t.Fatalf("audit=%d error=%v", audit, err)
			}
			if test.wantFailure {
				if versions != 1 || sessions != 2 {
					t.Fatalf("failed migration mutated versions=%d sessions=%d", versions, sessions)
				}
				for i, email := range test.emails {
					var stored string
					if err := repo.pool.QueryRow(ctx, `SELECT email FROM system_accounts WHERE id=$1`, ids[i]).Scan(&stored); err != nil || stored != email {
						t.Fatalf("identity changed on failure: %q error=%v", stored, err)
					}
				}
				var columnExists bool
				if err := repo.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='system_account_sessions' AND column_name='id')`).Scan(&columnExists); err != nil || columnExists {
					t.Fatalf("DDL did not roll back: %v %v", columnExists, err)
				}
				if _, err := repo.pool.Exec(ctx, `UPDATE system_accounts SET email=$2 WHERE id=$1`, ids[1], "fixed@example.com"); err != nil {
					t.Fatal(err)
				}
				if err := repo.Migrate(ctx); err != nil {
					t.Fatal("remediated upgrade", err)
				}
			} else if versions != 2 || sessions != 0 {
				t.Fatalf("upgrade versions=%d old sessions=%d", versions, sessions)
			}
			if err := repo.Transaction(ctx, func(tx Transaction) error {
				account, err := AccountByEmail(ctx, tx, "LEGACY@EXAMPLE.COM")
				if err != nil {
					return err
				}
				if account.PasswordHash != "preserved-hash" || account.Account.ID != ids[0] {
					t.Fatal("upgrade changed credential or ID")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Reapplying v2 must not revoke sessions created after the identity upgrade.
			if _, err := repo.pool.Exec(ctx, `INSERT INTO system_account_sessions(id,token_hash,account_id,created_at,expires_at,last_seen_at,idle_expires_at) VALUES(gen_random_uuid(),$1,$2,now(),now()+interval '1 day',now(),now()+interval '30 minutes')`, make([]byte, 32), ids[0]); err != nil {
				t.Fatal(err)
			}
			if err := repo.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM system_account_sessions`).Scan(&sessions); err != nil || sessions != 1 {
				t.Fatalf("idempotence revoked new session: %d %v", sessions, err)
			}
		})
	}
}

func TestPostgresAuditRetention(t *testing.T) {
	repo := integrationRepository(t)
	ctx := context.Background()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := repo.Transaction(ctx, func(tx Transaction) error {
		postgres := tx.(*postgresTransaction)
		if _, err := postgres.tx.Exec(ctx, `INSERT INTO system_account_audit(action,created_at) VALUES ('expired',CURRENT_TIMESTAMP-interval '90 days'-interval '1 microsecond'),('boundary',CURRENT_TIMESTAMP-interval '90 days'),('recent',CURRENT_TIMESTAMP-interval '1 day')`); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, AuditEvent{Action: "new", CreatedAt: time.Now().UTC()}); err != nil {
			return err
		}
		var old, retained int
		if err := postgres.tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE action='expired'),count(*) FILTER(WHERE action IN ('boundary','recent')) FROM system_account_audit`).Scan(&old, &retained); err != nil {
			return err
		}
		if old != 0 || retained != 2 {
			t.Fatalf("retention boundary: expired=%d retained=%d", old, retained)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.pool.Exec(ctx, `INSERT INTO system_account_audit(action,created_at) VALUES('rollback.expired',now()-interval '91 days')`); err != nil {
		t.Fatal(err)
	}
	err := repo.Transaction(ctx, func(tx Transaction) error {
		if err := tx.AppendAudit(ctx, AuditEvent{Action: "rollback.new", CreatedAt: time.Now().UTC()}); err != nil {
			return err
		}
		return ErrInvalidInput
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	var old, newEvents int
	if err := repo.pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE action='rollback.expired'),count(*) FILTER(WHERE action='rollback.new') FROM system_account_audit`).Scan(&old, &newEvents); err != nil || old != 1 || newEvents != 0 {
		t.Fatalf("audit rollback: old=%d new=%d error=%v", old, newEvents, err)
	}
}
