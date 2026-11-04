package systemaccounts

import (
	"context"
	"testing"
	"time"
)

func TestPostgresPersistentSessionUpgrade(t *testing.T) {
	repo := integrationRepository(t)
	ctx := context.Background()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s, err := NewService(repo, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.BootstrapAdmin(ctx, CreateAccountInput{Email: "persistent@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	login, err := s.Login(ctx, account.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	s, err = NewService(repo, Options{PersistentSessions: true, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(2, 0, 0)
	if _, err = s.Authenticate(ctx, login.Token); err != nil {
		t.Fatal("session upgrade was not persisted")
	}
	listed, err := s.ListSessions(ctx, login.Token)
	if err != nil || len(listed) != 1 || !listed[0].Persistent {
		t.Fatal("persistent metadata missing")
	}
	if err = s.Logout(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, login.Token); err != ErrUnauthenticated {
		t.Fatal("persistent session survived logout")
	}
}

func TestPostgresEmailAndSessionExtensions(t *testing.T) {
	repo := integrationRepository(t)
	ctx := context.Background()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s, err := NewService(repo, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := s.BootstrapAdmin(ctx, CreateAccountInput{Email: " ADMIN@Example.com ", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	login, err := s.LoginWithMetadata(ctx, admin.Email, testPassword, SessionMetadata{UserAgent: "Database test", IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Login(ctx, admin.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSessions(ctx, login.Token)
	if err != nil || len(list) != 2 {
		t.Fatalf("list=%+v %v", list, err)
	}
	for _, session := range list {
		if session.Current && session.UserAgent != "Database test" {
			t.Fatal("metadata not persisted")
		}
	}
	if err = s.RevokeOtherSessions(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, other.Token)
	expectError(t, err, ErrUnauthenticated)
	user, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "user@example.com", Password: testPassword, Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	// The database itself enforces uniqueness, not only service prechecks.
	err = repo.Transaction(ctx, func(tx Transaction) error {
		credentials, err := tx.AccountByID(ctx, user.ID)
		if err != nil {
			return err
		}
		credentials.Account.Email = admin.Email
		return tx.SaveAccount(ctx, credentials)
	})
	expectError(t, err, ErrConflict)
	_, err = s.UpdateAccountProfile(ctx, login.Token, user.ID, Profile{Email: "updated@example.com", DisplayName: "Updated"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Minute)
	_, err = s.Profile(ctx, login.Token)
	expectError(t, err, ErrUnauthenticated)
	if _, err = repo.PruneExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationV2RejectsMissingIdentityAtomically(t *testing.T) {
	repo := integrationRepository(t)
	ctx := context.Background()
	if _, err := repo.pool.Exec(ctx, migrationSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.pool.Exec(ctx, `CREATE TABLE system_account_migrations(version integer PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now()); INSERT INTO system_account_migrations(version) VALUES(1); INSERT INTO system_accounts(id,username,role,password_hash,created_at,updated_at) VALUES(gen_random_uuid(),'legacy','admin','unused',now(),now())`); err != nil {
		t.Fatal(err)
	}
	if err := repo.Migrate(ctx); err == nil {
		t.Fatal("migration invented missing email")
	}
	var applied bool
	if err := repo.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM system_account_migrations WHERE version=2)`).Scan(&applied); err != nil || applied {
		t.Fatalf("migration state=%v %v", applied, err)
	}
	if _, err := repo.pool.Exec(ctx, `UPDATE system_accounts SET email='Legacy@Example.com'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var email string
	if err := repo.pool.QueryRow(ctx, `SELECT email FROM system_accounts`).Scan(&email); err != nil || email != "legacy@example.com" {
		t.Fatalf("canonical email=%q %v", email, err)
	}
	if err := repo.Transaction(ctx, func(tx Transaction) error { _, err := AccountByEmail(ctx, tx, "LEGACY@EXAMPLE.COM"); return err }); err != nil {
		t.Fatal(err)
	}
}
