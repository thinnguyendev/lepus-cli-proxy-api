package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
)

type recoveryRepository struct {
	tx *recoveryTransaction
}

func (r recoveryRepository) Transaction(ctx context.Context, fn func(systemaccounts.Transaction) error) error {
	return fn(r.tx)
}

type recoveryTransaction struct {
	systemaccounts.Transaction
	account systemaccounts.Credentials
	saved   bool
	revoked bool
	event   systemaccounts.AuditEvent
}

func (tx *recoveryTransaction) AccountByEmail(_ context.Context, email string) (systemaccounts.Credentials, error) {
	if email != tx.account.Account.Email {
		return systemaccounts.Credentials{}, systemaccounts.ErrNotFound
	}
	return tx.account, nil
}

func (tx *recoveryTransaction) SaveAccount(_ context.Context, account systemaccounts.Credentials) error {
	tx.account, tx.saved = account, true
	return nil
}

func (tx *recoveryTransaction) DeleteSessions(_ context.Context, id string) error {
	if id != tx.account.Account.ID {
		return errors.New("wrong target")
	}
	tx.revoked = true
	return nil
}

func (tx *recoveryTransaction) AppendAudit(_ context.Context, event systemaccounts.AuditEvent) error {
	tx.event = event
	return nil
}

func TestRecoverAdmin(t *testing.T) {
	for _, role := range []systemaccounts.Role{systemaccounts.RoleAdmin, systemaccounts.RoleUser} {
		t.Run(string(role), func(t *testing.T) {
			tx := &recoveryTransaction{account: systemaccounts.Credentials{Account: systemaccounts.Account{ID: "target", Username: "operator", Email: "operator@example.org", Role: role, Disabled: true}}}
			err := recoverAdmin(context.Background(), recoveryRepository{tx}, " Operator@Example.org ", "a-long-test-password")
			if role == systemaccounts.RoleUser {
				if !errors.Is(err, systemaccounts.ErrForbidden) || tx.saved || tx.revoked {
					t.Fatalf("non-admin recovery: %v", err)
				}
				return
			}
			if err != nil || !tx.saved || !tx.revoked || tx.account.Account.Disabled || !tx.account.Account.MustChangePassword {
				t.Fatalf("recovery state: error=%v transaction=%+v", err, tx)
			}
			if !systemaccounts.VerifyPassword(tx.account.PasswordHash, "a-long-test-password") {
				t.Fatal("invalid recovery hash")
			}
			if tx.event.TargetID != "target" || tx.event.ActorID != "" || tx.event.Action != "account.local_recovery" {
				t.Fatalf("audit=%+v", tx.event)
			}
		})
	}
}

func TestParseOptions(t *testing.T) {
	for _, command := range []string{"bootstrap-admin", "reset-admin", "recover-admin"} {
		options, err := parseOptions([]string{command, "--email", "Operator@Example.org"}, &bytes.Buffer{})
		if err != nil || options.command != command || options.email != "operator@example.org" {
			t.Fatalf("parse %s: options=%+v error=%v", command, options, err)
		}
	}
	options, err := parseOptions([]string{"bootstrap-admin", "--username", "operator", "--display-name", "Operator", "--email", "operator@example.org"}, &bytes.Buffer{})
	if err != nil || options.displayName != "Operator" || options.email != "operator@example.org" {
		t.Fatalf("bootstrap profile: options=%+v error=%v", options, err)
	}
}

func TestParseRejectsSecretsWithoutEcho(t *testing.T) {
	secret := "not-a-real-secret"
	for _, args := range [][]string{
		{"bootstrap-admin", "--username", "operator", "--password=" + secret},
		{"reset-admin", "--username", "operator", secret},
		{secret},
		{"bootstrap-admin"},
		{"reset-admin", "--username", "operator", "--email", "operator@example.org"},
	} {
		var output bytes.Buffer
		_, err := parseOptions(args, &output)
		if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(output.String(), secret) {
			t.Fatalf("invalid arguments must fail without echo: error=%v output=%q", err, output.String())
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"reset-admin", "--help"}} {
		var output bytes.Buffer
		_, err := parseOptions(args, &output)
		if !errors.Is(err, flag.ErrHelp) || !strings.Contains(output.String(), databaseURLEnv) {
			t.Fatalf("help: error=%v output=%q", err, output.String())
		}
	}
}

func TestRunRequiresExplicitDatabase(t *testing.T) {
	t.Setenv(databaseURLEnv, "")
	var output bytes.Buffer
	err := run(context.Background(), []string{"bootstrap-admin", "--email", "operator@example.org"}, &output)
	if err == nil || !strings.Contains(err.Error(), databaseURLEnv) || output.Len() != 0 {
		t.Fatalf("missing database must fail before password input: error=%v output=%q", err, output.String())
	}
}

func TestAccountErrorsDoNotLeak(t *testing.T) {
	secret := "postgres://operator:secret@localhost/accounts"
	if err := accountError(errors.New(secret)); strings.Contains(err.Error(), secret) {
		t.Fatal("database error leaked")
	}
}

func TestReadConfirmedPassword(t *testing.T) {
	for _, test := range []struct {
		name         string
		password     string
		confirmation string
		readError    bool
		wantError    bool
	}{
		{name: "match", password: "a-long-test-password", confirmation: "a-long-test-password"},
		{name: "mismatch", password: "a-long-test-password", confirmation: "another-test-password", wantError: true},
		{name: "short", password: "short", wantError: true},
		{name: "too long", password: strings.Repeat("x", 1025), wantError: true},
		{name: "read failure", readError: true, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			var buffers [][]byte
			calls := 0
			password, err := readConfirmedPassword(&output, func() ([]byte, error) {
				if test.readError {
					return nil, errors.New("secret-bearing input error")
				}
				value := test.password
				if calls > 0 {
					value = test.confirmation
				}
				calls++
				buffer := []byte(value)
				buffers = append(buffers, buffer)
				return buffer, nil
			})
			if (err != nil) != test.wantError {
				t.Fatalf("password error=%v", err)
			}
			if !test.wantError && password != test.password {
				t.Fatal("password mismatch")
			}
			for _, buffer := range buffers {
				for _, b := range buffer {
					if b != 0 {
						t.Fatal("password buffer was not cleared")
					}
				}
			}
			if strings.Contains(output.String(), "test-password") {
				t.Fatal("password leaked in output")
			}
			if err != nil && strings.Contains(err.Error(), "secret-bearing") {
				t.Fatal("input error leaked")
			}
		})
	}
}
