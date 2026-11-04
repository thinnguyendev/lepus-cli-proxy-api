package systemaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEmailIdentityAndAdminEditing(t *testing.T) {
	s, repo, _, admin, login := setupService(t)
	ctx := context.Background()
	for _, email := range []string{"", "alias", "Name <a@example.com>", "a@example.com\n", "a b@example.com"} {
		_, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: email, Password: testPassword, Role: RoleUser})
		expectError(t, err, ErrInvalidInput)
	}
	user, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: " Reader@Example.COM ", Password: testPassword, Role: RoleUser})
	if err != nil || user.Email != "reader@example.com" {
		t.Fatalf("canonical account=%+v error=%v", user, err)
	}
	_, err = s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "READER@example.com", Password: testPassword, Role: RoleUser})
	expectError(t, err, ErrConflict)
	_, err = s.Login(ctx, admin.Username, testPassword)
	expectError(t, err, ErrInvalidCredentials)
	regular, err := s.Login(ctx, "READER@EXAMPLE.COM", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateProfile(ctx, regular.Token, Profile{DisplayName: "Reader", Email: "other@example.com"})
	expectError(t, err, ErrForbidden)
	_, err = s.UpdateAccountProfile(ctx, regular.Token, admin.ID, Profile{Email: "stolen@example.com"})
	expectError(t, err, ErrForbidden)
	_, err = s.UpdateAccountProfile(ctx, login.Token, user.ID, Profile{Email: admin.Email})
	expectError(t, err, ErrConflict)
	updated, err := s.UpdateAccountProfile(ctx, login.Token, user.ID, Profile{Email: "Renamed@Example.com", DisplayName: "Renamed"})
	if err != nil || updated.Email != "renamed@example.com" {
		t.Fatalf("edit=%+v %v", updated, err)
	}
	_, err = s.Profile(ctx, regular.Token)
	expectError(t, err, ErrUnauthenticated)
	_, err = s.Login(ctx, "reader@example.com", testPassword)
	expectError(t, err, ErrInvalidCredentials)
	if _, err = s.Login(ctx, "renamed@example.com", testPassword); err != nil {
		t.Fatal(err)
	}
	repo.failAudit = true
	_, err = s.UpdateAccountProfile(ctx, login.Token, user.ID, Profile{Email: "rollback@example.com"})
	if err == nil || repo.accounts[user.ID].Account.Email != "renamed@example.com" {
		t.Fatal("profile edit failed to roll back")
	}
}

func TestSessionMetadataAndSelectiveRevocation(t *testing.T) {
	s, repo, now, admin, first := setupService(t)
	ctx := context.Background()
	second, err := s.LoginWithMetadata(ctx, admin.Email, testPassword, SessionMetadata{UserAgent: "Test browser", IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSessions(ctx, first.Token)
	if err != nil || len(list) != 2 {
		t.Fatalf("sessions=%+v %v", list, err)
	}
	var secondID string
	current := 0
	for _, session := range list {
		if session.Current {
			current++
		} else {
			secondID = session.ID
			if session.UserAgent != "Test browser" {
				t.Fatal("metadata missing")
			}
		}
	}
	if current != 1 || secondID == "" {
		t.Fatal("current session marker")
	}
	encoded, _ := json.Marshal(list)
	if strings.Contains(string(encoded), first.Token) || strings.Contains(string(encoded), "Hash") {
		t.Fatal("session credential leaked")
	}
	*now = now.Add(10 * time.Minute)
	if _, err = s.Profile(ctx, first.Token); err != nil {
		t.Fatal(err)
	}
	hash, _ := tokenHash(first.Token)
	stored := repo.sessions[string(hash)]
	if !stored.LastSeenAt.Equal(*now) || !stored.IdleExpiresAt.Equal(now.Add(30*time.Minute)) {
		t.Fatal("idle touch missing")
	}
	if err = s.RevokeSession(ctx, first.Token, secondID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, second.Token)
	expectError(t, err, ErrUnauthenticated)
	expectError(t, s.RevokeSession(ctx, first.Token, secondID), ErrNotFound)
	third, err := s.Login(ctx, admin.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevokeOtherSessions(ctx, first.Token); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, third.Token)
	expectError(t, err, ErrUnauthenticated)
	list, err = s.ListSessions(ctx, first.Token)
	if err != nil || len(list) != 1 || !list[0].Current {
		t.Fatalf("others revoked: %+v %v", list, err)
	}
	*now = stored.IdleExpiresAt
	_, err = s.Profile(ctx, first.Token)
	expectError(t, err, ErrUnauthenticated)
}

func TestSessionOwnershipAndRollback(t *testing.T) {
	s, repo, _, _, login := setupService(t)
	ctx := context.Background()
	user, err := s.CreateAccount(ctx, login.Token, CreateAccountInput{Email: "user@example.com", Password: testPassword, Role: RoleUser, MustChangePassword: true})
	if err != nil {
		t.Fatal(err)
	}
	restricted, err := s.Login(ctx, user.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSessions(ctx, restricted.Token)
	if err != nil || len(list) != 1 {
		t.Fatal(err)
	}
	expectError(t, s.RevokeSession(ctx, login.Token, list[0].ID), ErrNotFound)
	repo.failAudit = true
	err = s.RevokeSession(ctx, restricted.Token, list[0].ID)
	if err == nil {
		t.Fatal("audit failure ignored")
	}
	repo.failAudit = false
	if _, err = s.Profile(ctx, restricted.Token); err != nil {
		t.Fatal("revocation not rolled back", err)
	}
	if err = s.RevokeSession(ctx, restricted.Token, list[0].ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Profile(ctx, restricted.Token)
	expectError(t, err, ErrUnauthenticated)
	if _, err = s.SearchAccounts(ctx, login.Token, "USER@", 0, 10); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SearchAccounts(ctx, login.Token, "", -1, 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}
