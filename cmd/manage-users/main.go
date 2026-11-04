// Command manage-users bootstraps and recovers local administrators without HTTP access.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
)

const databaseURLEnv = "CPA_ACCOUNTS_DATABASE_URL"

const usage = `Usage: manage-users <command> --email ADDRESS

Commands:
  bootstrap-admin  Create the first administrator in an empty account database.
  reset-admin      Recover an existing administrator and revoke their sessions.
  recover-admin    Alias for reset-admin.

bootstrap-admin also accepts --display-name and an optional --username alias.
Passwords are entered twice at a terminal, never through arguments or environment.
Set CPA_ACCOUNTS_DATABASE_URL to the isolated local-account PostgreSQL database.
`

type commandOptions struct {
	command     string
	username    string
	displayName string
	email       string
}

func parseOptions(args []string, output io.Writer) (commandOptions, error) {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, _ = io.WriteString(output, usage)
		return commandOptions{}, flag.ErrHelp
	}
	options := commandOptions{command: args[0]}
	switch options.command {
	case "bootstrap-admin", "reset-admin", "recover-admin":
	default:
		return commandOptions{}, errors.New("unknown command; use manage-users --help")
	}
	flags := flag.NewFlagSet(options.command, flag.ContinueOnError)
	// Suppress parser errors because an accidentally supplied argument may be a secret.
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.email, "email", "", "Administrator login email")
	if options.command == "bootstrap-admin" {
		flags.StringVar(&options.username, "username", "", "Optional alias (not a login identity)")
		flags.StringVar(&options.displayName, "display-name", "", "Display name")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = io.WriteString(output, usage)
			return commandOptions{}, flag.ErrHelp
		}
		return commandOptions{}, errors.New("invalid options; passwords must not be supplied as arguments; use manage-users --help")
	}
	if flags.NArg() != 0 {
		return commandOptions{}, errors.New("provide --email and no positional arguments; use manage-users --help")
	}
	email, err := systemaccounts.NormalizeEmail(options.email)
	if err != nil {
		return commandOptions{}, errors.New("provide a valid --email login identity; use manage-users --help")
	}
	options.email = email
	return options, nil
}

func readConfirmedPassword(output io.Writer, read func() ([]byte, error)) (string, error) {
	_, _ = io.WriteString(output, "New password (8–1024 bytes): ")
	password, err := read()
	_, _ = io.WriteString(output, "\n")
	defer clear(password)
	if err != nil {
		return "", errors.New("could not read password from terminal")
	}
	if len(password) < 8 || len(password) > 1024 {
		return "", errors.New("password must contain 8–1024 bytes")
	}
	_, _ = io.WriteString(output, "Confirm password: ")
	confirmation, err := read()
	_, _ = io.WriteString(output, "\n")
	defer clear(confirmation)
	if err != nil {
		return "", errors.New("could not read password confirmation from terminal")
	}
	if !bytes.Equal(password, confirmation) {
		return "", errors.New("passwords do not match")
	}
	return string(password), nil
}

func accountError(err error) error {
	switch {
	case errors.Is(err, systemaccounts.ErrAlreadyBootstrapped):
		return errors.New("account database is not empty; use reset-admin to recover an existing administrator")
	case errors.Is(err, systemaccounts.ErrNotFound):
		return errors.New("administrator not found")
	case errors.Is(err, systemaccounts.ErrForbidden):
		return errors.New("recovery requires an existing administrator account")
	case errors.Is(err, systemaccounts.ErrInvalidInput):
		return errors.New("invalid account details; provide a valid email login identity and a 8–1024 byte password")
	default:
		// Database errors can contain connection strings or credential-bearing statements.
		return errors.New("account operation failed; check database availability and permissions without exposing credentials")
	}
}

// recoverAdmin uses the exported repository transaction API for local-only recovery.
func recoverAdmin(ctx context.Context, repo systemaccounts.Repository, username, password string) error {
	hash, err := systemaccounts.HashPassword(password)
	if err != nil {
		return err
	}
	return repo.Transaction(ctx, func(tx systemaccounts.Transaction) error {
		account, err := systemaccounts.AccountByEmail(ctx, tx, username)
		if err != nil {
			return err
		}
		if account.Account.Role != systemaccounts.RoleAdmin {
			return systemaccounts.ErrForbidden
		}
		now := time.Now().UTC()
		account.PasswordHash = hash
		account.Account.Disabled = false
		account.Account.MustChangePassword = true
		account.Account.UpdatedAt = now
		if err := tx.SaveAccount(ctx, account); err != nil {
			return err
		}
		if err := tx.DeleteSessions(ctx, account.Account.ID); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, systemaccounts.AuditEvent{
			TargetID:  account.Account.ID,
			Action:    "account.local_recovery",
			CreatedAt: now,
		})
	})
}

func run(ctx context.Context, args []string, output io.Writer) error {
	options, err := parseOptions(args, output)
	if err != nil {
		return err
	}
	dsn := strings.TrimSpace(os.Getenv(databaseURLEnv))
	if dsn == "" {
		return fmt.Errorf("%s is required", databaseURLEnv)
	}
	fd := os.Stdin.Fd()
	if !term.IsTerminal(fd) {
		return errors.New("interactive terminal required; password input cannot be piped")
	}
	password, err := readConfirmedPassword(output, func() ([]byte, error) {
		return term.ReadPassword(fd)
	})
	if err != nil {
		return err
	}
	repo, err := systemaccounts.OpenPostgres(ctx, dsn)
	if err != nil {
		return errors.New("could not connect to the account database; check CPA_ACCOUNTS_DATABASE_URL and database availability")
	}
	defer repo.Close()
	if err := repo.Migrate(ctx); err != nil {
		return errors.New("could not migrate the account database; check database permissions")
	}
	service, err := systemaccounts.NewService(repo, systemaccounts.Options{})
	if err != nil {
		return errors.New("could not initialize the account service")
	}
	if options.command == "bootstrap-admin" {
		_, err = service.BootstrapAdmin(ctx, systemaccounts.CreateAccountInput{
			Username: options.username,
			Password: password,
			Profile:  systemaccounts.Profile{DisplayName: options.displayName, Email: options.email},
		})
		if err != nil {
			return accountError(err)
		}
		_, _ = io.WriteString(output, "First administrator created. Sign in using the password entered above.\n")
		return nil
	}
	if err := recoverAdmin(ctx, repo, options.email, password); err != nil {
		return accountError(err)
	}
	_, _ = io.WriteString(output, "Administrator recovered. Existing sessions were revoked; change the temporary password after signing in.\n")
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, "manage-users:", err)
		os.Exit(1)
	}
}
