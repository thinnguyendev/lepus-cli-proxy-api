package systemaccounts

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration tests create only an isolated schema inside a caller-provided database.
func integrationRepository(t *testing.T) *PostgresRepository {
	t.Helper()
	dsn := os.Getenv("SYSTEM_ACCOUNTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SYSTEM_ACCOUNTS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "system_accounts_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		base.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := base.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		base.Close()
	})
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := NewPostgresRepository(pool)
	if err != nil {
		pool.Close()
		t.Fatal(err)
	}
	t.Cleanup(repo.Close)
	return repo
}
func TestPostgresIntegration(t *testing.T) {
	repo := integrationRepository(t)
	ctx := context.Background()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(repo, Options{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := service.BootstrapAdmin(ctx, CreateAccountInput{Email: "admin@example.com", Username: "admin", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.Login(ctx, "admin@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateAccount(ctx, first.Token, CreateAccountInput{Email: "second@example.com", Username: "second", Password: testPassword, Role: RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	l2, err := service.Login(ctx, "second@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	// Independent repository and service instances exercise the database lock.
	otherRepo, _ := NewPostgresRepository(repo.pool)
	other, err := NewService(otherRepo, Options{})
	if err != nil {
		t.Fatal(err)
	}
	go func() { <-start; results <- service.SetAccess(ctx, first.Token, admin.ID, RoleUser, false) }()
	go func() { <-start; results <- other.SetAccess(ctx, l2.Token, second.ID, RoleUser, false) }()
	close(start)
	success, protected := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			success++
		} else if errors.Is(err, ErrFinalAdmin) {
			protected++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || protected != 1 {
		t.Fatalf("success=%d protected=%d", success, protected)
	}
	if err := repo.Transaction(ctx, func(tx Transaction) error {
		accounts, err := tx.Accounts(ctx)
		if err != nil {
			return err
		}
		if len(accounts) != 2 {
			t.Fatalf("accounts: %d", len(accounts))
		}
		account := accounts[0]
		c, err := tx.AccountByID(ctx, account.ID)
		if err != nil {
			return err
		}
		c.Account.DisplayName = "rolled back"
		if err := tx.SaveAccount(ctx, c); err != nil {
			return err
		}
		return ErrInvalidInput
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := repo.Transaction(ctx, func(tx Transaction) error {
		c, err := tx.AccountByID(ctx, admin.ID)
		if err != nil {
			return err
		}
		if c.Account.DisplayName == "rolled back" {
			t.Fatal("transaction did not roll back")
		}
		_, err = tx.AccountByID(ctx, "not-uuid")
		expectError(t, err, ErrNotFound)
		events, err := tx.Audit(ctx, 100)
		if err != nil {
			return err
		}
		if len(events) < 5 {
			t.Fatal("missing audit")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var rawTokens int
	if err := repo.pool.QueryRow(ctx, `SELECT count(*) FROM system_account_sessions WHERE octet_length(token_hash) <> 32`).Scan(&rawTokens); err != nil || rawTokens != 0 {
		t.Fatalf("session hashes: %d %v", rawTokens, err)
	}
	if _, err := repo.PruneExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}
}
func TestEnvironmentRequiresDSN(t *testing.T) {
	t.Setenv(DSNEnvironment, "")
	if _, err := OpenFromEnv(context.Background()); err == nil {
		t.Fatal("accepted missing DSN")
	}
	if _, err := NewPostgresRepository(nil); err != ErrInvalidInput {
		t.Fatal(err)
	}
	if _, err := OpenPostgres(context.Background(), ""); err != ErrInvalidInput {
		t.Fatal(err)
	}
}
