package opencodego

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func TestOpenCodeGoDeviceLogin(t *testing.T) {
	polls := 0
	c := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if r.Method == "POST" {
			raw, _ := io.ReadAll(r.Body)
			if json.Unmarshal(raw, &body) != nil || body["client_id"] != "opencode-cli" {
				t.Fatal("invalid client")
			}
		}
		code := 200
		var reply string
		switch r.URL.Path {
		case "/console/auth/device/code":
			if body["supports_org_scope"] != true {
				t.Fatal("missing org scope")
			}
			reply = `{"device_code":"private","user_code":"CODE","verification_uri_complete":"/console/device?code=CODE"}`
		case "/console/auth/device/token":
			if body["grant_type"] == "refresh_token" {
				if body["refresh_token"] != "initial" {
					t.Fatal("missing refresh token")
				}
				reply = `{"access_token":"next","expires_in":3600}`
			} else {
				polls++
				if body["device_code"] != "private" {
					t.Fatal("wrong code")
				}
				if polls == 1 {
					code = 400
					reply = `{"error":"authorization_pending"}`
				} else {
					reply = `{"access_token":"ok","refresh_token":"initial","expires_in":3600,"org_id":"org"}`
				}
			}
		case "/console/api/user":
			if r.Header.Get("Authorization") != "Bearer ok" {
				t.Fatal("missing bearer")
			}
			reply = `{"id":"u1","email":"user@example.com"}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	d, err := Start(ctx, c)
	if err != nil || d.Complete != "https://opencode.ai/console/device?code=CODE" || d.Interval != 5 {
		t.Fatal(err, d.Complete)
	}
	d.Interval = 0
	a, err := d.Poll(ctx, c)
	if err != nil || a.Metadata["organization_id"] != "org" || a.Provider != Provider || a.Label != "user@example.com" {
		t.Fatal("login failed", err)
	}
	if exp, ok := a.ExpirationTime(); !ok || time.Until(exp) < 50*time.Minute {
		t.Fatal("expiry missing")
	}
	b, err := Refresh(ctx, c, a)
	if err != nil || b.Metadata["access_token"] != "next" || b.Metadata["refresh_token"] != "initial" || a.Metadata["access_token"] != "ok" {
		t.Fatal("refresh failed", err)
	}
}
