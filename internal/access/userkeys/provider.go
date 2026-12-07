// Package userkeys authenticates per-account proxy API keys backed by the
// system accounts store. Keys carry the cpa-uk- prefix so unrelated credentials
// are never looked up.
package userkeys

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
	sdkaccess "github.com/router-for-me/CLIProxyAPI/v8/sdk/access"
)

// ProviderType identifies the registered access provider.
const ProviderType = "user-api-key"

// Repository is the subset of the account store the provider needs.
type Repository interface {
	AuthenticateUserKey(ctx context.Context, token string) (systemaccounts.UserKeyCredential, error)
}

type provider struct {
	repo Repository
}

// Register installs the user-key provider when a repository is available.
func Register(repo Repository) {
	if repo == nil {
		sdkaccess.UnregisterProvider(ProviderType)
		return
	}
	sdkaccess.RegisterProvider(ProviderType, &provider{repo: repo})
}

func (p *provider) Identifier() string { return ProviderType }

func (p *provider) Authenticate(ctx context.Context, r *http.Request) (*sdkaccess.Result, *sdkaccess.AuthError) {
	if p == nil || p.repo == nil || r == nil {
		return nil, sdkaccess.NewNotHandledError()
	}
	token := extractRequestKey(r)
	if token == "" {
		return nil, sdkaccess.NewNoCredentialsError()
	}
	if !strings.HasPrefix(token, systemaccounts.UserKeyPrefix) {
		return nil, sdkaccess.NewNotHandledError()
	}
	cred, err := p.repo.AuthenticateUserKey(ctx, token)
	if err != nil {
		if errors.Is(err, systemaccounts.ErrNotFound) || errors.Is(err, systemaccounts.ErrInvalidInput) {
			return nil, sdkaccess.NewInvalidCredentialError()
		}
		return nil, sdkaccess.NewInternalAuthError("user key authentication failed", err)
	}
	if cred.Disabled || cred.Status != systemaccounts.StatusActive {
		return nil, sdkaccess.NewDeniedError("account is not active", http.StatusForbidden)
	}
	return &sdkaccess.Result{
		Provider:  ProviderType,
		Principal: cred.Key.ID,
		Metadata: map[string]string{
			"account_id": cred.AccountID,
			"key_id":     cred.Key.ID,
			"key_name":   cred.Key.Name,
		},
	}, nil
}

func extractRequestKey(r *http.Request) string {
	for _, header := range []string{"Authorization", "X-Goog-Api-Key", "X-Api-Key"} {
		value := strings.TrimSpace(r.Header.Get(header))
		if value == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(header), "authorization") {
			parts := strings.SplitN(value, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
				return strings.TrimSpace(parts[1])
			}
			return value
		}
		return value
	}
	if r.URL != nil {
		if key := strings.TrimSpace(r.URL.Query().Get("key")); key != "" {
			return key
		}
		if token := strings.TrimSpace(r.URL.Query().Get("auth_token")); token != "" {
			return token
		}
	}
	return ""
}
