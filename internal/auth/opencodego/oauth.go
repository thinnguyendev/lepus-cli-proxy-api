package opencodego

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/MoeForge/moego/json"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

const Provider = "opencode-go"
const console = "https://opencode.ai/console"
const clientID = "opencode-cli"
const UserAgent = "opencode/1.18.31"

type Device struct {
	Code     string `json:"device_code"`
	UserCode string `json:"user_code"`
	URI      string `json:"verification_uri"`
	Complete string `json:"verification_uri_complete"`
	Expires  int    `json:"expires_in"`
	Interval int    `json:"interval"`
}
type token struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	Org     string `json:"org_id"`
	Error   string `json:"error"`
}

func request(ctx context.Context, client *http.Client, path string, body map[string]any, bearer string, out any) error {
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, console+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("OpenCode Console unavailable")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || json.Unmarshal(raw, out) != nil {
		return errors.New("invalid OpenCode Console response")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("OpenCode Console HTTP %d", res.StatusCode)
	}
	return nil
}

func Start(ctx context.Context, client *http.Client) (Device, error) {
	var d Device
	err := request(ctx, client, "/auth/device/code", map[string]any{"client_id": clientID, "supports_org_scope": true}, "", &d)
	if err != nil {
		return Device{}, err
	}
	if d.Complete == "" {
		d.Complete = d.URI
	}
	base, _ := url.Parse(console + "/")
	u, err := base.Parse(d.Complete)
	if err != nil || d.Complete == "" || u.Scheme != "https" || u.Host != base.Host || u.User != nil || d.Code == "" || d.UserCode == "" {
		return Device{}, errors.New("invalid OpenCode device response")
	}
	d.Complete = u.String()
	if d.Interval <= 0 || d.Interval > 600 {
		d.Interval = 5
	}
	if d.Expires <= 0 || d.Expires > 1800 {
		d.Expires = 600
	}
	return d, nil
}

func (t token) apply(m map[string]any) {
	m["access_token"] = t.Access
	if t.Refresh != "" {
		m["refresh_token"] = t.Refresh
	}
	if t.Org != "" {
		m["organization_id"] = t.Org
	}
	now := time.Now().UTC()
	m["last_refresh"] = now.Format(time.RFC3339)
	if t.Expires > 0 {
		m["expired"] = now.Add(time.Duration(t.Expires) * time.Second).Format(time.RFC3339)
	} else {
		delete(m, "expired")
	}
}

func (d Device) Poll(ctx context.Context, client *http.Client) (*coreauth.Auth, error) {
	delay := time.Duration(d.Interval) * time.Second
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		var t token
		err := request(ctx, client, "/auth/device/token", map[string]any{"client_id": clientID, "device_code": d.Code, "grant_type": "urn:ietf:params:oauth:grant-type:device_code"}, "", &t)
		switch t.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			delay += 5 * time.Second
			continue
		case "access_denied", "expired_token":
			return nil, errors.New("OpenCode authorization denied or expired")
		}
		if err != nil || t.Access == "" || t.Error != "" {
			return nil, errors.New("OpenCode token exchange failed")
		}
		var user struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		}
		if request(ctx, client, "/api/user", nil, t.Access, &user) != nil {
			user.ID = ""
			user.Email = ""
		}
		identity := user.ID
		if identity == "" {
			identity = user.Email
		}
		if identity == "" {
			identity = d.Code
		}
		name := fmt.Sprintf("opencode-go-%x.json", sha256.Sum256([]byte(identity+"\x00"+t.Org)))
		m := map[string]any{"type": Provider, "email": user.Email, "account_id": user.ID}
		t.apply(m)
		return &coreauth.Auth{ID: name, FileName: name, Provider: Provider, Label: user.Email, Metadata: m, Status: coreauth.StatusActive}, nil
	}
}

func Refresh(ctx context.Context, client *http.Client, a *coreauth.Auth) (*coreauth.Auth, error) {
	refresh, _ := a.Metadata["refresh_token"].(string)
	if refresh == "" {
		return nil, errors.New("OpenCode sign-in required")
	}
	var t token
	err := request(ctx, client, "/auth/device/token", map[string]any{"client_id": clientID, "grant_type": "refresh_token", "refresh_token": refresh}, "", &t)
	if err != nil || t.Access == "" || t.Error != "" {
		return nil, errors.New("OpenCode refresh failed")
	}
	updated := a.Clone()
	t.apply(updated.Metadata)
	return updated, nil
}
