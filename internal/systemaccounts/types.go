// Package systemaccounts provides standalone PostgreSQL-backed system authentication.
package systemaccounts

import (
	"context"
	"errors"
	"time"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

var (
	ErrInvalidInput           = errors.New("invalid account input")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrUnauthenticated        = errors.New("invalid or expired session")
	ErrForbidden              = errors.New("administrator role required")
	ErrPasswordChangeRequired = errors.New("password change required")
	ErrNotFound               = errors.New("account not found")
	ErrConflict               = errors.New("account already exists")
	ErrFinalAdmin             = errors.New("cannot remove the final active administrator")
	ErrAlreadyBootstrapped    = errors.New("accounts already bootstrapped")
)

// Account contains no password material and is safe to serialize.
type Account struct {
	ID                 string    `json:"id"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"display_name"`
	Email              string    `json:"email"`
	Role               Role      `json:"role"`
	Disabled           bool      `json:"disabled"`
	MustChangePassword bool      `json:"must_change_password"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}
type Credentials struct {
	Account      Account
	PasswordHash string `json:"-"`
}
type Session struct {
	ID            string
	Hash          []byte `json:"-"`
	AccountID     string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	LastSeenAt    time.Time
	IdleExpiresAt time.Time
	UserAgent     string
	IP            string
}
type LoginResult struct {
	Account   Account   `json:"account"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}
type Profile struct {
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}
type CreateAccountInput struct {
	Email              string
	Username           string
	Password           string
	Profile            Profile
	Role               Role
	MustChangePassword bool
}
type AuditEvent struct {
	ID        int64     `json:"id"`
	ActorID   string    `json:"actor_id"`
	TargetID  string    `json:"target_id"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

// Repository must run callbacks atomically and serialize account/session mutations,
// including reads used for authorization and the final-administrator invariant.
type Repository interface {
	Transaction(context.Context, func(Transaction) error) error
}
type Transaction interface {
	AccountByID(context.Context, string) (Credentials, error)
	AccountByUsername(context.Context, string) (Credentials, error)
	Accounts(context.Context) ([]Account, error)
	InsertAccount(context.Context, Credentials) error
	SaveAccount(context.Context, Credentials) error
	SessionByHash(context.Context, []byte) (Session, error)
	InsertSession(context.Context, Session) error
	DeleteSession(context.Context, []byte) error
	DeleteSessions(context.Context, string) error
	AppendAudit(context.Context, AuditEvent) error
	Audit(context.Context, int) ([]AuditEvent, error)
}
