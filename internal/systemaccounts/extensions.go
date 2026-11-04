package systemaccounts

import (
	"context"
	"errors"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// NormalizeEmail defines the sole login identity; aliases are never login credentials.
func NormalizeEmail(value string) (string, error) {
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", ErrInvalidInput
	}
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) < 3 || len(value) > 254 || strings.ContainsAny(value, "\x00\r\n ") {
		return "", ErrInvalidInput
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || !strings.Contains(value, "@") {
		return "", ErrInvalidInput
	}
	return value, nil
}

type emailTransaction interface {
	AccountByEmail(context.Context, string) (Credentials, error)
}

func accountByEmail(ctx context.Context, tx Transaction, email string) (Credentials, error) {
	if extended, ok := tx.(emailTransaction); ok {
		return extended.AccountByEmail(ctx, email)
	}
	accounts, err := tx.Accounts(ctx)
	if err != nil {
		return Credentials{}, err
	}
	for _, account := range accounts {
		if account.Email == email {
			return tx.AccountByID(ctx, account.ID)
		}
	}
	return Credentials{}, ErrNotFound
}

// AccountByEmail exposes canonical identity lookup to local recovery tools.
func AccountByEmail(ctx context.Context, tx Transaction, email string) (Credentials, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return Credentials{}, err
	}
	return accountByEmail(ctx, tx, normalized)
}

type SessionMetadata struct {
	UserAgent string `json:"user_agent"`
	IP        string `json:"ip"`
}

type SessionInfo struct {
	Persistent    bool      `json:"persistent"`
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	LastSeenAt    time.Time `json:"last_seen_at"`
	IdleExpiresAt time.Time `json:"idle_expires_at"`
	UserAgent     string    `json:"user_agent"`
	IP            string    `json:"ip"`
	Current       bool      `json:"current"`
}

type sessionTransaction interface {
	Sessions(context.Context, string) ([]Session, error)
	SaveSession(context.Context, Session) error
}

func saveSession(ctx context.Context, tx Transaction, session Session) error {
	if extended, ok := tx.(sessionTransaction); ok {
		return extended.SaveSession(ctx, session)
	}
	return errors.New("session metadata storage unavailable")
}
func sessions(ctx context.Context, tx Transaction, id string) ([]Session, error) {
	extended, ok := tx.(sessionTransaction)
	if !ok {
		return nil, errors.New("session listing unavailable")
	}
	return extended.Sessions(ctx, id)
}

// UpdateAccountProfile changes a target's identity only under administrator authorization.
func (s *Service) UpdateAccountProfile(ctx context.Context, token, targetID string, profile Profile) (Account, error) {
	email, err := NormalizeEmail(profile.Email)
	if err != nil {
		return Account{}, err
	}
	profile.Email = email
	if err := validateProfile(profile); err != nil {
		return Account{}, err
	}
	var result Account
	err = s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, false, true)
		if err != nil {
			return err
		}
		target, err := tx.AccountByID(ctx, targetID)
		if err != nil {
			return err
		}
		existing, err := accountByEmail(ctx, tx, email)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err == nil && existing.Account.ID != targetID {
			return ErrConflict
		}
		changed := target.Account.Email != email
		target.Account.Email, target.Account.DisplayName = email, profile.DisplayName
		target.Account.UpdatedAt = s.now().UTC()
		if err := tx.SaveAccount(ctx, target); err != nil {
			return err
		}
		if changed {
			if err := tx.DeleteSessions(ctx, targetID); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, tx, actor.Account.ID, targetID, "account.profile_updated"); err != nil {
			return err
		}
		result = target.Account
		return nil
	})
	return result, err
}

// ListSessions returns active self-owned metadata without token material.
func (s *Service) ListSessions(ctx context.Context, token string) ([]SessionInfo, error) {
	result := []SessionInfo{}
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		current, err := tokenHash(token)
		if err != nil {
			return err
		}
		stored, err := sessions(ctx, tx, actor.Account.ID)
		if err != nil {
			return err
		}
		now := s.now()
		for _, session := range stored {
			if !now.Before(session.ExpiresAt) || !now.Before(session.IdleExpiresAt) {
				continue
			}
			result = append(result, SessionInfo{Persistent: session.ExpiresAt.Equal(persistentSessionExpiry()), ID: session.ID, CreatedAt: session.CreatedAt, ExpiresAt: session.ExpiresAt, LastSeenAt: session.LastSeenAt, IdleExpiresAt: session.IdleExpiresAt, UserAgent: session.UserAgent, IP: session.IP, Current: string(current) == string(session.Hash)})
		}
		sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
		return nil
	})
	return result, err
}

// RevokeSession cannot address a session belonging to another account.
func (s *Service) RevokeSession(ctx context.Context, token, sessionID string) error {
	if _, err := uuid.Parse(sessionID); err != nil {
		return ErrNotFound
	}
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		stored, err := sessions(ctx, tx, actor.Account.ID)
		if err != nil {
			return err
		}
		for _, session := range stored {
			if session.ID != sessionID {
				continue
			}
			if err := tx.DeleteSession(ctx, session.Hash); err != nil {
				return err
			}
			return s.audit(ctx, tx, actor.Account.ID, actor.Account.ID, "session.revoked")
		}
		return ErrNotFound
	})
}

func (s *Service) RevokeOtherSessions(ctx context.Context, token string) error {
	return s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, token, true, false)
		if err != nil {
			return err
		}
		current, err := tokenHash(token)
		if err != nil {
			return err
		}
		stored, err := sessions(ctx, tx, actor.Account.ID)
		if err != nil {
			return err
		}
		for _, session := range stored {
			if string(session.Hash) == string(current) {
				continue
			}
			if err := tx.DeleteSession(ctx, session.Hash); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, actor.Account.ID, actor.Account.ID, "sessions.others_revoked")
	})
}

type AccountPage struct {
	Accounts []Account `json:"accounts"`
	Total    int       `json:"total"`
}

func (s *Service) SearchAccounts(ctx context.Context, token, query string, offset, limit int) (AccountPage, error) {
	if offset < 0 || limit < 1 || limit > 100 || len(query) > 254 {
		return AccountPage{}, ErrInvalidInput
	}
	accounts, err := s.ListAccounts(ctx, token)
	if err != nil {
		return AccountPage{}, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	filtered := []Account{}
	for _, account := range accounts {
		if strings.Contains(strings.ToLower(account.Email+" "+account.DisplayName), query) {
			filtered = append(filtered, account)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Email < filtered[j].Email })
	page := AccountPage{Accounts: []Account{}, Total: len(filtered)}
	if offset < len(filtered) {
		end := len(filtered)
		if limit < len(filtered)-offset {
			end = offset + limit
		}
		page.Accounts = filtered[offset:end]
	}
	return page, nil
}
