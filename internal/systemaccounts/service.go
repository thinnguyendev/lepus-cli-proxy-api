package systemaccounts

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Options struct {
	// PersistentSessions keeps sessions valid until explicitly revoked.
	PersistentSessions bool
	SessionTTL         time.Duration
	IdleTTL            time.Duration
	// Now permits deterministic expiration tests. Nil uses time.Now.
	Now func() time.Time
}
type Service struct {
	persistent bool
	repo       Repository
	ttl        time.Duration
	idleTTL    time.Duration
	now        func() time.Time
	dummyHash  string
}

func NewService(repo Repository, opts Options) (*Service, error) {
	if repo == nil {
		return nil, ErrInvalidInput
	}
	if opts.SessionTTL == 0 {
		opts.SessionTTL = 24 * time.Hour
	}
	if opts.SessionTTL < time.Minute || opts.SessionTTL > 30*24*time.Hour {
		return nil, ErrInvalidInput
	}
	if opts.IdleTTL == 0 {
		opts.IdleTTL = 30 * time.Minute
		if opts.IdleTTL > opts.SessionTTL {
			opts.IdleTTL = opts.SessionTTL
		}
	}
	if opts.IdleTTL < time.Minute || opts.IdleTTL > opts.SessionTTL {
		return nil, ErrInvalidInput
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	dummy, err := HashPassword(uuid.NewString())
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, ttl: opts.SessionTTL, idleTTL: opts.IdleTTL, now: opts.Now, dummyHash: dummy, persistent: opts.PersistentSessions}, nil
}

func (s *Service) PersistentSessions() bool { return s.persistent }

func persistentSessionExpiry() time.Time {
	return time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)
}

func normalizeUsername(username string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if len(username) < 3 || len(username) > 64 {
		return "", ErrInvalidInput
	}
	for _, c := range username {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return "", ErrInvalidInput
		}
	}
	return username, nil
}
func validateProfile(p Profile) error {
	if !utf8.ValidString(p.DisplayName) || len(p.DisplayName) > 200 || strings.ContainsAny(p.DisplayName, "\x00\r\n") || len(p.Email) > 254 {
		return ErrInvalidInput
	}
	if p.Email != "" {
		if _, err := NormalizeEmail(p.Email); err != nil {
			return err
		}
	}
	return nil
}
func prepareAccount(input CreateAccountInput, now time.Time) (Credentials, error) {
	emailInput := input.Email
	if emailInput == "" {
		emailInput = input.Profile.Email
	}
	email, err := NormalizeEmail(emailInput)
	if err != nil {
		return Credentials{}, err
	}
	if input.Email != "" && input.Profile.Email != "" {
		other, err := NormalizeEmail(input.Profile.Email)
		if err != nil || other != email {
			return Credentials{}, ErrInvalidInput
		}
	}
	username := uuid.NewString()
	if input.Username != "" {
		username, err = normalizeUsername(input.Username)
		if err != nil {
			return Credentials{}, err
		}
	}
	input.Profile.Email = email
	if input.Role != RoleAdmin && input.Role != RoleUser {
		return Credentials{}, ErrInvalidInput
	}
	if err := validateProfile(input.Profile); err != nil {
		return Credentials{}, err
	}
	hash, err := HashPassword(input.Password)
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{Account: Account{ID: uuid.NewString(), Username: username, DisplayName: input.Profile.DisplayName, Email: input.Profile.Email, Role: input.Role, MustChangePassword: input.MustChangePassword, CreatedAt: now, UpdatedAt: now}, PasswordHash: hash}, nil
}
func (s *Service) audit(ctx context.Context, tx Transaction, actor, target, action string) error {
	return tx.AppendAudit(ctx, AuditEvent{ActorID: actor, TargetID: target, Action: action, CreatedAt: s.now().UTC()})
}

// BootstrapAdmin succeeds only when the account table is empty. No default password is supplied.
func (s *Service) BootstrapAdmin(ctx context.Context, input CreateAccountInput) (Account, error) {
	input.Role = RoleAdmin
	account, err := prepareAccount(input, s.now().UTC())
	if err != nil {
		return Account{}, err
	}
	err = s.repo.Transaction(ctx, func(tx Transaction) error {
		accounts, err := tx.Accounts(ctx)
		if err != nil {
			return err
		}
		if len(accounts) != 0 {
			return ErrAlreadyBootstrapped
		}
		if existing, err := accountByEmail(ctx, tx, account.Account.Email); err == nil && existing.Account.ID != account.Account.ID {
			return ErrConflict
		} else if err != nil && err != ErrNotFound {
			return err
		}
		if err := tx.InsertAccount(ctx, account); err != nil {
			return err
		}
		return s.audit(ctx, tx, account.Account.ID, account.Account.ID, "account.bootstrap")
	})
	if err != nil {
		return Account{}, err
	}
	return account.Account, nil
}

// Login returns a token once; only its SHA-256 digest is persisted.
func (s *Service) Login(ctx context.Context, email, password string) (LoginResult, error) {
	return s.LoginWithMetadata(ctx, email, password, SessionMetadata{})
}

func (s *Service) LoginWithMetadata(ctx context.Context, email, password string, metadata SessionMetadata) (LoginResult, error) {
	if len(metadata.UserAgent) > 512 || len(metadata.IP) > 64 || strings.ContainsAny(metadata.UserAgent+metadata.IP, "\x00\r\n") {
		return LoginResult{}, ErrInvalidInput
	}
	normalized, normalizeErr := NormalizeEmail(email)
	if len(password) > 1024 {
		return LoginResult{}, ErrInvalidCredentials
	}
	var result LoginResult
	rejected := false
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := accountByEmail(ctx, tx, normalized)
		if err != nil && err != ErrNotFound {
			return err
		}
		hash := s.dummyHash
		if err == nil {
			hash = account.PasswordHash
		}
		valid := VerifyPassword(hash, password)
		if normalizeErr != nil || err == ErrNotFound || !valid || account.Account.Disabled {
			rejected = true
			target := ""
			if err == nil {
				target = account.Account.ID
			}
			return s.audit(ctx, tx, "", target, "login.failed")
		}
		token, hashBytes, err := newToken()
		if err != nil {
			return err
		}
		now := s.now().UTC()
		session := Session{ID: uuid.NewString(), Hash: hashBytes, AccountID: account.Account.ID, CreatedAt: now, ExpiresAt: now.Add(s.ttl), LastSeenAt: now, IdleExpiresAt: now.Add(s.idleTTL), UserAgent: metadata.UserAgent, IP: metadata.IP}
		if s.persistent {
			session.ExpiresAt, session.IdleExpiresAt = persistentSessionExpiry(), persistentSessionExpiry()
		}
		if session.IdleExpiresAt.After(session.ExpiresAt) {
			session.IdleExpiresAt = session.ExpiresAt
		}
		if err := tx.InsertSession(ctx, session); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, account.Account.ID, account.Account.ID, "login.succeeded"); err != nil {
			return err
		}
		result = LoginResult{Account: account.Account, Token: token, ExpiresAt: session.ExpiresAt}
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	if rejected {
		return LoginResult{}, ErrInvalidCredentials
	}
	return result, nil
}

// LoginOAuth authenticates or provisions an account from an external SSO identity.
// The first provisioned account becomes the administrator; later sign-ups stay
// pending until an administrator approves them. Pending accounts still receive a
// session so the client can render the approval notice.
func (s *Service) LoginOAuth(ctx context.Context, provider, subject, email, displayName string, metadata SessionMetadata) (LoginResult, error) {
	if len(metadata.UserAgent) > 512 || len(metadata.IP) > 64 || strings.ContainsAny(metadata.UserAgent+metadata.IP, "\x00\r\n") {
		return LoginResult{}, ErrInvalidInput
	}
	normalized, normalizeErr := NormalizeEmail(email)
	provider = strings.ToLower(strings.TrimSpace(provider))
	subject = strings.TrimSpace(subject)
	if normalizeErr != nil || provider == "" || len(provider) > 40 || subject == "" || len(subject) > 255 {
		return LoginResult{}, ErrInvalidInput
	}
	var result LoginResult
	rejected := false
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		accounts, err := tx.Accounts(ctx)
		if err != nil {
			return err
		}
		var account Credentials
		found := false
		for _, candidate := range accounts {
			if candidate.SSOProvider == provider && candidate.SSOSubject == subject {
				account, err = tx.AccountByID(ctx, candidate.ID)
				if err != nil {
					return err
				}
				found = true
				break
			}
		}
		if !found {
			account, err = accountByEmail(ctx, tx, normalized)
			if err != nil && err != ErrNotFound {
				return err
			}
			found = err == nil
		}
		if found {
			if account.Account.Disabled {
				rejected = true
				return s.audit(ctx, tx, "", account.Account.ID, "login.failed")
			}
			if account.Account.SSOProvider == "" {
				account.Account.SSOProvider = provider
				account.Account.SSOSubject = subject
				account.Account.UpdatedAt = s.now().UTC()
				if err := tx.SaveAccount(ctx, account); err != nil {
					return err
				}
			}
		} else {
			role := RoleUser
			status := StatusPending
			adminExists := false
			for _, candidate := range accounts {
				if candidate.Role == RoleAdmin && candidate.Status == StatusActive && !candidate.Disabled {
					adminExists = true
					break
				}
			}
			if !adminExists {
				role, status = RoleAdmin, StatusActive
			}
			username, errUser := ssoUsername(normalized)
			if errUser != nil {
				return errUser
			}
			password, errPass := HashPassword(uuid.NewString() + uuid.NewString())
			if errPass != nil {
				return errPass
			}
			now := s.now().UTC()
			account = Credentials{Account: Account{
				ID: uuid.NewString(), Username: username, DisplayName: displayName,
				Email: normalized, Role: role, Status: status, Group: "",
				SSOProvider: provider, SSOSubject: subject,
				CreatedAt: now, UpdatedAt: now,
			}, PasswordHash: password}
			if err := tx.InsertAccount(ctx, account); err != nil {
				return err
			}
			if err := s.audit(ctx, tx, account.Account.ID, account.Account.ID, "account.sso_created"); err != nil {
				return err
			}
		}
		token, hashBytes, err := newToken()
		if err != nil {
			return err
		}
		now := s.now().UTC()
		session := Session{ID: uuid.NewString(), Hash: hashBytes, AccountID: account.Account.ID, CreatedAt: now, ExpiresAt: now.Add(s.ttl), LastSeenAt: now, IdleExpiresAt: now.Add(s.idleTTL), UserAgent: metadata.UserAgent, IP: metadata.IP}
		if s.persistent {
			session.ExpiresAt, session.IdleExpiresAt = persistentSessionExpiry(), persistentSessionExpiry()
		}
		if session.IdleExpiresAt.After(session.ExpiresAt) {
			session.IdleExpiresAt = session.ExpiresAt
		}
		if err := tx.InsertSession(ctx, session); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, account.Account.ID, account.Account.ID, "login.succeeded"); err != nil {
			return err
		}
		result = LoginResult{Account: account.Account, Token: token, ExpiresAt: session.ExpiresAt}
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	if rejected {
		return LoginResult{}, ErrInvalidCredentials
	}
	return result, nil
}

// ssoUsername derives a schema-compliant username from an email address.
func ssoUsername(email string) (string, error) {
	local := strings.SplitN(email, "@", 2)[0]
	var b strings.Builder
	for _, r := range strings.ToLower(local) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	name := strings.Trim(b.String(), "-_.")
	if len(name) < 3 {
		name = "user-" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	}
	if len(name) > 48 {
		name = name[:48]
	}
	return normalizeUsername(name)
}

func (s *Service) authenticate(ctx context.Context, tx Transaction, token string, allowForced, admin bool) (Credentials, error) {
	hash, err := tokenHash(token)
	if err != nil {
		return Credentials{}, err
	}
	session, err := tx.SessionByHash(ctx, hash)
	if err == ErrNotFound {
		return Credentials{}, ErrUnauthenticated
	}
	if err != nil {
		return Credentials{}, err
	}
	if !s.now().Before(session.ExpiresAt) || !s.now().Before(session.IdleExpiresAt) {
		return Credentials{}, ErrUnauthenticated
	}
	account, err := tx.AccountByID(ctx, session.AccountID)
	if err == ErrNotFound {
		return Credentials{}, ErrUnauthenticated
	}
	if err != nil {
		return Credentials{}, err
	}
	if account.Account.Disabled {
		return Credentials{}, ErrUnauthenticated
	}
	if !allowForced && account.Account.MustChangePassword {
		return Credentials{}, ErrPasswordChangeRequired
	}
	if admin && account.Account.Role != RoleAdmin {
		return Credentials{}, ErrForbidden
	}
	session.LastSeenAt = s.now().UTC()
	session.IdleExpiresAt = session.LastSeenAt.Add(s.idleTTL)
	if s.persistent {
		// Upgrade still-valid sessions without reviving expired or revoked sessions.
		session.ExpiresAt, session.IdleExpiresAt = persistentSessionExpiry(), persistentSessionExpiry()
	}
	if session.IdleExpiresAt.After(session.ExpiresAt) {
		session.IdleExpiresAt = session.ExpiresAt
	}
	if err := saveSession(ctx, tx, session); err != nil {
		return Credentials{}, err
	}
	return account, nil
}

// Authenticate enforces forced password changes. Use Profile or ChangePassword for restricted sessions.
func (s *Service) Authenticate(ctx context.Context, token string) (Account, error) {
	var result Account
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := s.authenticate(ctx, tx, token, false, false)
		result = account.Account
		return err
	})
	return result, err
}

// Profile permits a restricted session to inspect its own account.
func (s *Service) Profile(ctx context.Context, token string) (Account, error) {
	var result Account
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := s.authenticate(ctx, tx, token, true, false)
		result = account.Account
		return err
	})
	return result, err
}
func (s *Service) UpdateProfile(ctx context.Context, token string, profile Profile) (Account, error) {
	if err := validateProfile(profile); err != nil {
		return Account{}, err
	}
	var result Account
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := s.authenticate(ctx, tx, token, false, false)
		if err != nil {
			return err
		}
		if profile.Email != "" {
			email, err := NormalizeEmail(profile.Email)
			if err != nil {
				return err
			}
			if email != account.Account.Email {
				return ErrForbidden
			}
		}
		account.Account.DisplayName = profile.DisplayName
		account.Account.UpdatedAt = s.now().UTC()
		if err := tx.SaveAccount(ctx, account); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, account.Account.ID, account.Account.ID, "profile.updated"); err != nil {
			return err
		}
		result = account.Account
		return nil
	})
	return result, err
}

// ChangePassword clears the forced-change flag and revokes every session, including the caller's.
func (s *Service) ChangePassword(ctx context.Context, token, currentPassword, newPassword string) error {
	if currentPassword == newPassword {
		return ErrInvalidInput
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		if !VerifyPassword(account.PasswordHash, currentPassword) {
			return ErrInvalidCredentials
		}
		account.PasswordHash = hash
		account.Account.MustChangePassword = false
		account.Account.UpdatedAt = s.now().UTC()
		if err := tx.SaveAccount(ctx, account); err != nil {
			return err
		}
		if err := tx.DeleteSessions(ctx, account.Account.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, account.Account.ID, account.Account.ID, "password.changed")
	})
}
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		account, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		hash, err := tokenHash(token)
		if err != nil {
			return err
		}
		if err := tx.DeleteSession(ctx, hash); err != nil {
			return err
		}
		return s.audit(ctx, tx, account.Account.ID, account.Account.ID, "session.logged_out")
	})
}
func (s *Service) CreateAccount(ctx context.Context, token string, input CreateAccountInput) (Account, error) {
	account, err := prepareAccount(input, s.now().UTC())
	if err != nil {
		return Account{}, err
	}
	err = s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, false, true)
		if err != nil {
			return err
		}
		if existing, err := accountByEmail(ctx, tx, account.Account.Email); err == nil && existing.Account.ID != account.Account.ID {
			return ErrConflict
		} else if err != nil && err != ErrNotFound {
			return err
		}
		if err := tx.InsertAccount(ctx, account); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor.Account.ID, account.Account.ID, "account.created")
	})
	if err != nil {
		return Account{}, err
	}
	return account.Account, nil
}
func (s *Service) ListAccounts(ctx context.Context, token string) ([]Account, error) {
	var accounts []Account
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		if _, err := s.authenticate(ctx, tx, token, false, true); err != nil {
			return err
		}
		var err error
		accounts, err = tx.Accounts(ctx)
		return err
	})
	return accounts, err
}

// SetAccess changes role and disabled state atomically, protecting the final active admin.
func (s *Service) SetAccess(ctx context.Context, token, targetID string, role Role, disabled bool) error {
	if role != RoleUser && role != RoleAdmin {
		return ErrInvalidInput
	}
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, false, true)
		if err != nil {
			return err
		}
		target, err := tx.AccountByID(ctx, targetID)
		if err != nil {
			return err
		}
		if target.Account.Role == RoleAdmin && !target.Account.Disabled && (role != RoleAdmin || disabled) {
			accounts, err := tx.Accounts(ctx)
			if err != nil {
				return err
			}
			active := 0
			for _, account := range accounts {
				if account.Role == RoleAdmin && !account.Disabled {
					active++
				}
			}
			if active <= 1 {
				return ErrFinalAdmin
			}
		}
		target.Account.Role, target.Account.Disabled, target.Account.UpdatedAt = role, disabled, s.now().UTC()
		if err := tx.SaveAccount(ctx, target); err != nil {
			return err
		}
		if err := tx.DeleteSessions(ctx, targetID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor.Account.ID, targetID, "account.access_changed")
	})
}

// ResetPassword is admin-only and requires the target to change their temporary password.
func (s *Service) ResetPassword(ctx context.Context, token, targetID, temporaryPassword string) error {
	hash, err := HashPassword(temporaryPassword)
	if err != nil {
		return err
	}
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, false, true)
		if err != nil {
			return err
		}
		target, err := tx.AccountByID(ctx, targetID)
		if err != nil {
			return err
		}
		target.PasswordHash = hash
		target.Account.MustChangePassword = true
		target.Account.UpdatedAt = s.now().UTC()
		if err := tx.SaveAccount(ctx, target); err != nil {
			return err
		}
		if err := tx.DeleteSessions(ctx, targetID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor.Account.ID, targetID, "password.reset")
	})
}

// RevokeSessions allows self-revocation (including restricted sessions) or admin revocation.
func (s *Service) RevokeSessions(ctx context.Context, token, targetID string) error {
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		if targetID != actor.Account.ID {
			if actor.Account.MustChangePassword {
				return ErrPasswordChangeRequired
			}
			if actor.Account.Role != RoleAdmin {
				return ErrForbidden
			}
		}
		if _, err := tx.AccountByID(ctx, targetID); err != nil {
			return err
		}
		if err := tx.DeleteSessions(ctx, targetID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor.Account.ID, targetID, "sessions.revoked")
	})
}
func (s *Service) Audit(ctx context.Context, token string, limit int) ([]AuditEvent, error) {
	if limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("%w: audit limit must be 1..1000", ErrInvalidInput)
	}
	var events []AuditEvent
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		if _, err := s.authenticate(ctx, tx, token, false, true); err != nil {
			return err
		}
		var err error
		events, err = tx.Audit(ctx, limit)
		return err
	})
	return events, err
}
