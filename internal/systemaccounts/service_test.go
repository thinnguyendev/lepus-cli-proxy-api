package systemaccounts

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type memoryRepository struct {
	mu        sync.Mutex
	accounts  map[string]Credentials
	sessions  map[string]Session
	events    []AuditEvent
	failAudit bool
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{accounts: map[string]Credentials{}, sessions: map[string]Session{}}
}
func (m *memoryRepository) Transaction(ctx context.Context, fn func(Transaction) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	copy := newMemoryRepository()
	copy.failAudit = m.failAudit
	for id, a := range m.accounts {
		copy.accounts[id] = a
	}
	for hash, s := range m.sessions {
		copy.sessions[hash] = s
	}
	copy.events = append(copy.events, m.events...)
	if err := fn(copy); err != nil {
		return err
	}
	m.accounts, m.sessions, m.events = copy.accounts, copy.sessions, copy.events
	return nil
}
func (m *memoryRepository) AccountByID(_ context.Context, id string) (Credentials, error) {
	a, ok := m.accounts[id]
	if !ok {
		return a, ErrNotFound
	}
	return a, nil
}
func (m *memoryRepository) AccountByUsername(_ context.Context, name string) (Credentials, error) {
	for _, a := range m.accounts {
		if a.Account.Username == name {
			return a, nil
		}
	}
	return Credentials{}, ErrNotFound
}
func (m *memoryRepository) AccountByEmail(_ context.Context, email string) (Credentials, error) {
	for _, account := range m.accounts {
		if account.Account.Email == email {
			return account, nil
		}
	}
	return Credentials{}, ErrNotFound
}
func (m *memoryRepository) SaveSession(_ context.Context, session Session) error {
	if _, ok := m.sessions[string(session.Hash)]; !ok {
		return ErrNotFound
	}
	m.sessions[string(session.Hash)] = session
	return nil
}
func (m *memoryRepository) Sessions(_ context.Context, id string) ([]Session, error) {
	result := []Session{}
	for _, session := range m.sessions {
		if session.AccountID == id {
			result = append(result, session)
		}
	}
	return result, nil
}
func (m *memoryRepository) Accounts(context.Context) ([]Account, error) {
	result := []Account{}
	for _, a := range m.accounts {
		result = append(result, a.Account)
	}
	return result, nil
}
func (m *memoryRepository) InsertAccount(ctx context.Context, c Credentials) error {
	if _, err := m.AccountByUsername(ctx, c.Account.Username); err == nil {
		return ErrConflict
	}
	if _, err := m.AccountByEmail(ctx, c.Account.Email); err == nil {
		return ErrConflict
	}
	m.accounts[c.Account.ID] = c
	return nil
}
func (m *memoryRepository) SaveAccount(_ context.Context, c Credentials) error {
	if _, ok := m.accounts[c.Account.ID]; !ok {
		return ErrNotFound
	}
	m.accounts[c.Account.ID] = c
	return nil
}
func (m *memoryRepository) SessionByHash(_ context.Context, hash []byte) (Session, error) {
	s, ok := m.sessions[string(hash)]
	if !ok {
		return s, ErrNotFound
	}
	return s, nil
}
func (m *memoryRepository) InsertSession(_ context.Context, s Session) error {
	m.sessions[string(s.Hash)] = s
	return nil
}
func (m *memoryRepository) DeleteSession(_ context.Context, hash []byte) error {
	delete(m.sessions, string(hash))
	return nil
}
func (m *memoryRepository) DeleteSessions(_ context.Context, id string) error {
	for h, s := range m.sessions {
		if s.AccountID == id {
			delete(m.sessions, h)
		}
	}
	return nil
}
func (m *memoryRepository) AppendAudit(_ context.Context, e AuditEvent) error {
	if m.failAudit {
		return errors.New("audit unavailable")
	}
	e.ID = int64(len(m.events) + 1)
	m.events = append(m.events, e)
	return nil
}
func (m *memoryRepository) Audit(_ context.Context, limit int) ([]AuditEvent, error) {
	events := []AuditEvent{}
	for i := len(m.events) - 1; i >= 0 && len(events) < limit; i-- {
		events = append(events, m.events[i])
	}
	return events, nil
}

const testPassword = "test-password-1234"

func TestPersistentSessionsSurviveInactivityAndRemainRevocable(t *testing.T) {
	s, repo, now, _, login := setupService(t)
	s.persistent = true
	// Still-valid sessions are upgraded when used, without a new login.
	if _, err := s.Authenticate(context.Background(), login.Token); err != nil {
		t.Fatal(err)
	}
	*now = now.AddDate(2, 0, 0)
	var restartErr error
	s, restartErr = NewService(repo, Options{PersistentSessions: true, Now: func() time.Time { return *now }})
	if restartErr != nil {
		t.Fatal(restartErr)
	}
	if _, err := s.Authenticate(context.Background(), login.Token); err != nil {
		t.Fatal("persistent session expired")
	}
	listed, err := s.ListSessions(context.Background(), login.Token)
	if err != nil || len(listed) != 1 || !listed[0].Persistent {
		t.Fatal("persistent session metadata missing")
	}
	// Disabled accounts remain blocked even with a persistent token.
	for id, account := range repo.accounts {
		account.Account.Disabled = true
		repo.accounts[id] = account
	}
	if _, err := s.Authenticate(context.Background(), login.Token); err != ErrUnauthenticated {
		t.Fatal("disabled account retained access")
	}
	for id, account := range repo.accounts {
		account.Account.Disabled = false
		repo.accounts[id] = account
	}
	if err := s.Logout(context.Background(), login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(context.Background(), login.Token); err != ErrUnauthenticated {
		t.Fatal("revoked session retained access")
	}
	newLogin, err := s.Login(context.Background(), "admin@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	*now = now.AddDate(2, 0, 0)
	if _, err = s.Authenticate(context.Background(), newLogin.Token); err != nil {
		t.Fatal("new persistent session expired")
	}
}

func TestPersistentModeDoesNotReviveExpiredSessions(t *testing.T) {
	s, _, now, _, login := setupService(t)
	s.persistent = true
	*now = now.Add(time.Hour)
	if _, err := s.Authenticate(context.Background(), login.Token); err != ErrUnauthenticated {
		t.Fatal("expired session revived")
	}
}

func setupService(t *testing.T) (*Service, *memoryRepository, *time.Time, Account, LoginResult) {
	t.Helper()
	repo := newMemoryRepository()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service, err := NewService(repo, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := service.BootstrapAdmin(context.Background(), CreateAccountInput{Email: "admin@example.com", Username: "Admin", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(context.Background(), "ADMIN@EXAMPLE.COM", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return service, repo, &now, admin, login
}
func expectError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAccountLifecycle(t *testing.T) {
	s, repo, _, admin, login := setupService(t)
	ctx := context.Background()
	if admin.Username != "admin" {
		t.Fatal("username not normalized")
	}
	if _, err := s.BootstrapAdmin(ctx, CreateAccountInput{Email: "second@example.com", Username: "second", Password: testPassword}); err != ErrAlreadyBootstrapped {
		t.Fatalf("bootstrap: %v", err)
	}
	if _, err := s.Login(ctx, "admin@example.com", "wrong"); err != ErrInvalidCredentials {
		t.Fatalf("login: %v", err)
	}
	if _, err := s.Login(ctx, "missing@example.com", testPassword); err != ErrInvalidCredentials {
		t.Fatalf("unknown login: %v", err)
	}
	user, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "reader@example.com", Username: "reader", Password: testPassword, Role: RoleUser, MustChangePassword: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "reader@example.com", Username: "READER", Password: testPassword, Role: RoleUser}); err != ErrConflict {
		t.Fatalf("duplicate: %v", err)
	}
	restricted, err := s.Login(ctx, "reader@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, restricted.Token)
	expectError(t, err, ErrPasswordChangeRequired)
	_, err = s.Profile(ctx, restricted.Token)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateProfile(ctx, restricted.Token, Profile{DisplayName: "blocked"})
	expectError(t, err, ErrPasswordChangeRequired)
	expectError(t, s.ChangePassword(ctx, restricted.Token, "wrong", "new-password-1234"), ErrInvalidCredentials)
	if err := s.ChangePassword(ctx, restricted.Token, testPassword, "new-password-1234"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, restricted.Token)
	expectError(t, err, ErrUnauthenticated)
	regular, err := s.Login(ctx, "reader@example.com", "new-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateProfile(ctx, regular.Token, Profile{DisplayName: "Reader", Email: "reader@example.com"})
	if err != nil || updated.DisplayName != "Reader" {
		t.Fatalf("profile: %+v %v", updated, err)
	}
	_, err = s.ListAccounts(ctx, regular.Token)
	expectError(t, err, ErrForbidden)
	expectError(t, s.SetAccess(ctx, regular.Token, admin.ID, RoleUser, false), ErrForbidden)
	expectError(t, s.RevokeSessions(ctx, regular.Token, admin.ID), ErrForbidden)
	if err := s.ResetPassword(ctx, login.Token, user.ID, "temporary-password"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, regular.Token)
	expectError(t, err, ErrUnauthenticated)
	reset, err := s.Login(ctx, "reader@example.com", "temporary-password")
	if err != nil || !reset.Account.MustChangePassword {
		t.Fatalf("reset: %+v %v", reset, err)
	}
	if err := s.RevokeSessions(ctx, reset.Token, user.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, reset.Token)
	expectError(t, err, ErrUnauthenticated)
	events, err := s.Audit(ctx, login.Token, 100)
	if err != nil || len(events) < 10 {
		t.Fatalf("audit: %d %v", len(events), err)
	}
	for _, session := range repo.sessions {
		if len(session.Hash) != 32 || string(session.Hash) == login.Token {
			t.Fatal("raw token persisted")
		}
	}
	if err := s.Logout(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, login.Token)
	expectError(t, err, ErrUnauthenticated)
}

func TestExpirationAndValidation(t *testing.T) {
	s, _, now, _, login := setupService(t)
	ctx := context.Background()
	*now = login.ExpiresAt
	_, err := s.Authenticate(ctx, login.Token)
	expectError(t, err, ErrUnauthenticated)
	for _, token := range []string{"", "not-a-token", login.Token + "="} {
		_, err := s.Profile(ctx, token)
		expectError(t, err, ErrUnauthenticated)
	}
	for _, name := range []string{"a", "bad name", "ümlaut", "../"} {
		_, err := normalizeUsername(name)
		expectError(t, err, ErrInvalidInput)
	}
	for _, profile := range []Profile{{Email: "Name <user@example.com>"}, {DisplayName: "bad\x00"}, {Email: "bad"}} {
		expectError(t, validateProfile(profile), ErrInvalidInput)
	}
	_, err = NewService(nil, Options{})
	expectError(t, err, ErrInvalidInput)
	_, err = NewService(newMemoryRepository(), Options{SessionTTL: time.Second})
	expectError(t, err, ErrInvalidInput)
}

func TestFinalAdminAndDisabledAccounts(t *testing.T) {
	s, _, _, admin, login := setupService(t)
	ctx := context.Background()
	expectError(t, s.SetAccess(ctx, login.Token, admin.ID, RoleUser, false), ErrFinalAdmin)
	expectError(t, s.SetAccess(ctx, login.Token, admin.ID, RoleAdmin, true), ErrFinalAdmin)
	second, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "second@example.com", Username: "second", Password: testPassword, Role: RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	secondLogin, err := s.Login(ctx, "second@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAccess(ctx, login.Token, second.ID, RoleAdmin, true); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, secondLogin.Token)
	expectError(t, err, ErrUnauthenticated)
	_, err = s.Login(ctx, "second@example.com", testPassword)
	expectError(t, err, ErrInvalidCredentials)
	expectError(t, s.SetAccess(ctx, login.Token, admin.ID, RoleUser, false), ErrFinalAdmin)
	if err := s.SetAccess(ctx, login.Token, second.ID, RoleAdmin, false); err != nil {
		t.Fatal(err)
	}
	secondLogin, err = s.Login(ctx, "second@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAccess(ctx, secondLogin.Token, admin.ID, RoleUser, false); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, login.Token)
	expectError(t, err, ErrUnauthenticated)
}

func TestConcurrentFinalAdminProtection(t *testing.T) {
	s, _, _, first, l1 := setupService(t)
	ctx := context.Background()
	second, err := s.CreateAccount(ctx, l1.Token, CreateAccountInput{Email: "second@example.com", Username: "second", Password: testPassword, Role: RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	l2, err := s.Login(ctx, "second@example.com", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, item := range []struct{ token, id string }{{l1.Token, first.ID}, {l2.Token, second.ID}} {
		go func(token, id string) { <-start; results <- s.SetAccess(ctx, token, id, RoleUser, false) }(item.token, item.id)
	}
	close(start)
	successes := 0
	protected := 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrFinalAdmin) {
			protected++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || protected != 1 {
		t.Fatalf("success=%d protected=%d", successes, protected)
	}
}

func TestAuditFailureRollsBack(t *testing.T) {
	s, repo, _, admin, login := setupService(t)
	ctx := context.Background()
	repo.failAudit = true
	if _, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "rollback@example.com", Username: "rollback", Password: testPassword, Role: RoleUser}); err == nil {
		t.Fatal("expected audit failure")
	}
	if len(repo.accounts) != 1 {
		t.Fatal("account write not rolled back")
	}
	old := repo.accounts[admin.ID]
	if err := s.ChangePassword(ctx, login.Token, testPassword, "changed-password"); err == nil {
		t.Fatal("expected audit failure")
	}
	if repo.accounts[admin.ID].PasswordHash != old.PasswordHash || len(repo.sessions) != 1 {
		t.Fatal("password/session mutation not rolled back")
	}
	if _, err := s.Login(ctx, "admin@example.com", testPassword); err == nil {
		t.Fatal("expected audit failure")
	}
	if len(repo.sessions) != 1 {
		t.Fatal("session insert not rolled back")
	}
}

func TestPasswordsAndTokens(t *testing.T) {
	hash, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if hash == second || !VerifyPassword(hash, testPassword) || VerifyPassword(hash, "wrong") {
		t.Fatal("password verification failed")
	}
	for _, bad := range []string{"", "$argon2id$v=19$m=4294967295,t=3,p=2$AAAA$AAAA", "$argon2id$v=19$m=65536,t=999,p=2$AAAA$AAAA", "$argon2id$v=19$m=65536,t=3,p=0$AAAA$AAAA", hash + "$"} {
		if VerifyPassword(bad, testPassword) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if _, err := HashPassword("short"); err != ErrInvalidInput {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		token, hash, err := newToken()
		if err != nil || len(token) != 43 || len(hash) != 32 || seen[token] {
			t.Fatal(fmt.Sprintf("bad token: %v", err))
		}
		seen[token] = true
	}
}
