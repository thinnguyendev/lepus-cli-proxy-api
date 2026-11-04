package systemaccounts

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func adminUpdatePointer[T any](value T) *T { return &value }

type adminUpdateRepository struct {
	*memoryRepository
	calls int
	wrap  func(*memoryRepository) Transaction
}

func (r *adminUpdateRepository) Transaction(ctx context.Context, fn func(Transaction) error) error {
	r.calls++
	return r.memoryRepository.Transaction(ctx, func(tx Transaction) error {
		if r.wrap != nil {
			return fn(r.wrap(tx.(*memoryRepository)))
		}
		return fn(tx)
	})
}

type adminUpdateFailureTransaction struct {
	*memoryRepository
	fail string
}

func (tx *adminUpdateFailureTransaction) SaveAccount(ctx context.Context, account Credentials) error {
	if tx.fail == "save" {
		return errors.New("save unavailable")
	}
	return tx.memoryRepository.SaveAccount(ctx, account)
}

func (tx *adminUpdateFailureTransaction) DeleteSessions(ctx context.Context, id string) error {
	if tx.fail == "sessions" {
		return errors.New("sessions unavailable")
	}
	return tx.memoryRepository.DeleteSessions(ctx, id)
}

func TestUpdateAccountValidatesBeforeTransaction(t *testing.T) {
	s, memory, _, admin, login := setupService(t)
	repo := &adminUpdateRepository{memoryRepository: memory}
	s.repo = repo
	for _, input := range []UpdateAccountInput{
		{},
		{DisplayName: adminUpdatePointer("bad\nname")},
		{DisplayName: adminUpdatePointer(strings.Repeat("x", 201))},
		{Email: adminUpdatePointer("")},
		{Email: adminUpdatePointer("bad")},
		{Role: adminUpdatePointer(Role("owner"))},
		{Password: adminUpdatePointer("short"), DisplayName: adminUpdatePointer("not committed")},
	} {
		account, err := s.UpdateAccount(context.Background(), login.Token, admin.ID, input)
		expectError(t, err, ErrInvalidInput)
		if account != (Account{}) || repo.calls != 0 {
			t.Fatal("invalid patch entered a transaction or returned an account")
		}
	}
}

func TestUpdateAccountCombinedPatch(t *testing.T) {
	s, memory, now, _, login := setupService(t)
	ctx := context.Background()
	target, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "target@example.com", Password: testPassword, Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	oldLogin, err := s.Login(ctx, target.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	repo := &adminUpdateRepository{memoryRepository: memory}
	s.repo = repo
	*now = now.Add(time.Minute)
	beforeEvents := len(memory.events)
	updated, err := s.UpdateAccount(ctx, login.Token, target.ID, UpdateAccountInput{
		DisplayName: adminUpdatePointer("Updated"), Email: adminUpdatePointer(" NEW@EXAMPLE.COM "),
		Role: adminUpdatePointer(RoleAdmin), Disabled: adminUpdatePointer(false), Password: adminUpdatePointer("temporary-password"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.calls != 1 || updated != memory.accounts[target.ID].Account || updated.Email != "new@example.com" || updated.DisplayName != "Updated" || updated.Role != RoleAdmin || updated.Disabled || !updated.MustChangePassword || !updated.UpdatedAt.Equal(*now) {
		t.Fatalf("unexpected committed patch: %+v, transactions=%d", updated, repo.calls)
	}
	if !VerifyPassword(memory.accounts[target.ID].PasswordHash, "temporary-password") {
		t.Fatal("temporary password was not saved")
	}
	for i, action := range []string{"account.profile_updated", "password.reset", "account.access_changed"} {
		event := memory.events[beforeEvents+i]
		if event.Action != action || event.ActorID != login.Account.ID || event.TargetID != target.ID {
			t.Fatalf("unexpected audit: %+v", event)
		}
	}
	if len(memory.events) != beforeEvents+3 {
		t.Fatal("unexpected audit count")
	}
	_, err = s.Profile(ctx, oldLogin.Token)
	expectError(t, err, ErrUnauthenticated)
	_, err = s.Login(ctx, target.Email, testPassword)
	expectError(t, err, ErrInvalidCredentials)
	fresh, err := s.Login(ctx, updated.Email, "temporary-password")
	if err != nil || !fresh.Account.MustChangePassword {
		t.Fatalf("reset login: %+v %v", fresh, err)
	}
	_, err = s.Authenticate(ctx, fresh.Token)
	expectError(t, err, ErrPasswordChangeRequired)
}

func TestUpdateAccountOptionalFieldsAndSessions(t *testing.T) {
	for _, item := range []struct {
		name   string
		input  UpdateAccountInput
		revoke bool
	}{
		{"display clear", UpdateAccountInput{DisplayName: adminUpdatePointer("")}, false},
		{"same email", UpdateAccountInput{Email: adminUpdatePointer("ADMIN@EXAMPLE.COM")}, false},
		{"same access", UpdateAccountInput{Role: adminUpdatePointer(RoleAdmin), Disabled: adminUpdatePointer(false)}, false},
		{"email change", UpdateAccountInput{Email: adminUpdatePointer("new@example.com")}, true},
	} {
		t.Run(item.name, func(t *testing.T) {
			s, repo, _, admin, login := setupService(t)
			before := repo.accounts[admin.ID]
			updated, err := s.UpdateAccount(context.Background(), login.Token, admin.ID, item.input)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Role != before.Account.Role || updated.Disabled != before.Account.Disabled || updated.MustChangePassword || updated.Username != before.Account.Username || repo.accounts[admin.ID].PasswordHash != before.PasswordHash {
				t.Fatal("omitted fields changed")
			}
			_, err = s.Profile(context.Background(), login.Token)
			if item.revoke {
				expectError(t, err, ErrUnauthenticated)
			} else if err != nil {
				t.Fatalf("session should survive: %v", err)
			}
		})
	}
}

func TestUpdateAccountFailuresRollBack(t *testing.T) {
	for _, failure := range []string{"conflict", "final admin", "save", "sessions", "audit"} {
		t.Run(failure, func(t *testing.T) {
			s, memory, now, admin, login := setupService(t)
			ctx := context.Background()
			_, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "taken@example.com", Password: testPassword, Role: RoleUser})
			if err != nil {
				t.Fatal(err)
			}
			input := UpdateAccountInput{DisplayName: adminUpdatePointer("Changed"), Email: adminUpdatePointer("new@example.com"), Password: adminUpdatePointer("temporary-password")}
			var want error
			switch failure {
			case "conflict":
				input.Email = adminUpdatePointer("taken@example.com")
				want = ErrConflict
			case "final admin":
				input.Disabled = adminUpdatePointer(true)
				want = ErrFinalAdmin
			case "audit":
				memory.failAudit = true
			}
			repo := &adminUpdateRepository{memoryRepository: memory, wrap: func(tx *memoryRepository) Transaction {
				return &adminUpdateFailureTransaction{memoryRepository: tx, fail: failure}
			}}
			s.repo = repo
			beforeAccounts := make(map[string]Credentials)
			for id, account := range memory.accounts {
				beforeAccounts[id] = account
			}
			beforeSessions := make(map[string]Session)
			for hash, session := range memory.sessions {
				beforeSessions[hash] = session
			}
			beforeEvents := append([]AuditEvent(nil), memory.events...)
			*now = now.Add(time.Minute)
			result, err := s.UpdateAccount(ctx, login.Token, admin.ID, input)
			if err == nil {
				t.Fatal("expected failure")
			}
			if want != nil {
				expectError(t, err, want)
			}
			if result != (Account{}) || repo.calls != 1 || !reflect.DeepEqual(beforeAccounts, memory.accounts) || !reflect.DeepEqual(beforeSessions, memory.sessions) || !reflect.DeepEqual(beforeEvents, memory.events) {
				t.Fatal("failed update committed account, session, or audit changes")
			}
		})
	}
}

func TestUpdateAccountAccessAndPasswordRevokeSessions(t *testing.T) {
	for _, item := range []struct {
		name  string
		input UpdateAccountInput
	}{
		{"role", UpdateAccountInput{Role: adminUpdatePointer(RoleAdmin)}},
		{"disabled", UpdateAccountInput{Disabled: adminUpdatePointer(true)}},
		{"password", UpdateAccountInput{Password: adminUpdatePointer(testPassword)}},
	} {
		t.Run(item.name, func(t *testing.T) {
			s, repo, _, _, login := setupService(t)
			ctx := context.Background()
			target, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "target@example.com", Password: testPassword, Role: RoleUser, MustChangePassword: true})
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if _, err := s.Login(ctx, target.Email, testPassword); err != nil {
					t.Fatal(err)
				}
			}
			updated, err := s.UpdateAccount(ctx, login.Token, target.ID, item.input)
			if err != nil {
				t.Fatal(err)
			}
			if !updated.MustChangePassword || updated.Email != target.Email || (item.input.Role != nil && updated.Role != *item.input.Role) || (item.input.Disabled != nil && updated.Disabled != *item.input.Disabled) {
				t.Fatalf("unexpected access/password update: %+v", updated)
			}
			for _, session := range repo.sessions {
				if session.AccountID == target.ID {
					t.Fatal("target session survived update")
				}
			}
			if _, err := s.Authenticate(ctx, login.Token); err != nil {
				t.Fatalf("unrelated actor session revoked: %v", err)
			}
		})
	}
}

func TestUpdateAccountAuthorization(t *testing.T) {
	s, repo, now, admin, login := setupService(t)
	ctx := context.Background()
	user, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "user@example.com", Password: testPassword, Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	userLogin, err := s.Login(ctx, user.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	input := UpdateAccountInput{DisplayName: adminUpdatePointer("Changed")}
	_, err = s.UpdateAccount(ctx, userLogin.Token, admin.ID, input)
	expectError(t, err, ErrForbidden)
	_, err = s.UpdateAccount(ctx, "invalid", admin.ID, input)
	expectError(t, err, ErrUnauthenticated)
	_, err = s.UpdateAccount(ctx, login.Token, "missing", input)
	expectError(t, err, ErrNotFound)
	forced := repo.accounts[admin.ID]
	forced.Account.MustChangePassword = true
	repo.accounts[admin.ID] = forced
	_, err = s.UpdateAccount(ctx, login.Token, user.ID, input)
	expectError(t, err, ErrPasswordChangeRequired)
	forced.Account.MustChangePassword = false
	forced.Account.Disabled = true
	repo.accounts[admin.ID] = forced
	_, err = s.UpdateAccount(ctx, login.Token, user.ID, input)
	expectError(t, err, ErrUnauthenticated)
	forced.Account.Disabled = false
	repo.accounts[admin.ID] = forced
	*now = login.ExpiresAt
	_, err = s.UpdateAccount(ctx, login.Token, user.ID, input)
	expectError(t, err, ErrUnauthenticated)
}

func TestUpdateAccountConcurrentFinalAdmin(t *testing.T) {
	s, repo, _, first, login := setupService(t)
	ctx := context.Background()
	second, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "second@example.com", Password: testPassword, Role: RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	secondLogin, err := s.Login(ctx, second.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, actor := range []LoginResult{login, secondLogin} {
		go func(actor LoginResult) {
			<-start
			_, err := s.UpdateAccount(ctx, actor.Token, actor.Account.ID, UpdateAccountInput{Role: adminUpdatePointer(RoleUser), DisplayName: adminUpdatePointer("demoted")})
			results <- err
		}(actor)
	}
	close(start)
	successes, protected := 0, 0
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
		t.Fatalf("successes=%d protected=%d", successes, protected)
	}
	for _, id := range []string{first.ID, second.ID} {
		account := repo.accounts[id].Account
		if account.Role == RoleAdmin && account.DisplayName == "demoted" {
			t.Fatal("rejected admin patch partially committed")
		}
	}
}
