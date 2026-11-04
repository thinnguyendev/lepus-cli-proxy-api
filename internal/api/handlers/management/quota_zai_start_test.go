package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestZAIStartQuotaUsesZCodeSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/zcode-plan/billing/balance" || r.URL.Query().Get("app_version") != zaiStartVersion || r.Header.Get("Authorization") != "Bearer zcode-session" || r.Header.Get("X-Device-Mid") != "4dfd7362-58d4-49e6-b6e0-f056d60565e4" {
			t.Error("incorrect Start Plan request")
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"plans":[{"name":"Start Plan","status":"active"}],"balances":[{"total_units":"100","used_units":20,"remaining_units":"80","period_end":1800000000}]}}`))
	}))
	defer server.Close()
	z := zaiClient{client: server.Client(), zcode: server.URL}
	data, err := z.startQuota(context.Background(), zaiStartCredential{Token: "zcode-session", Device: "4dfd7362-58d4-49e6-b6e0-f056d60565e4"})
	if err != nil || len(data.Plans) != 1 || len(data.Balances) != 1 || string(data.Balances[0].Remaining) != `"80"` {
		t.Fatalf("unexpected Start Plan response: %+v, %v", data, err)
	}
}

func TestZAIStartQuotaErrors(t *testing.T) {
	for _, body := range []string{`{"code":0,"data":{}}`, `{"code":401,"msg":"secret-session"}`, `invalid`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		z := zaiClient{client: server.Client(), zcode: server.URL}
		_, err := z.startQuota(context.Background(), zaiStartCredential{Token: "secret-session", Device: "4dfd7362-58d4-49e6-b6e0-f056d60565e4"})
		server.Close()
		if err == nil || strings.Contains(err.Error(), "secret-session") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestZAIStartCredentialPersistence(t *testing.T) {
	h := &Handler{configFilePath: filepath.Join(t.TempDir(), "config.yaml")}
	if _, err := h.loadZAIStartCredential("api-key"); err == nil {
		t.Fatal("missing session should require login")
	}
	if err := h.saveZAIStartCredential("api-key", "zcode-session"); err != nil {
		t.Fatal(err)
	}
	first, err := h.loadZAIStartCredential("api-key")
	if err != nil {
		t.Fatal(err)
	}
	if _, parseErr := uuid.Parse(first.Device); parseErr != nil {
		t.Fatal("new device must be a UUID")
	}
	if err = h.saveZAIStartCredential("api-key", "new-session"); err != nil {
		t.Fatal(err)
	}
	second, err := h.loadZAIStartCredential("api-key")
	if err != nil || second.Token != "new-session" || second.Device != first.Device {
		t.Fatal("session/device persistence failed")
	}
	info, err := os.Stat(h.zaiStartPath("api-key"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("credential permissions must be private")
	}
	if strings.Contains(h.zaiStartPath("api-key"), "api-key") {
		t.Fatal("key leaked in path")
	}
}

func TestZAIStartLegacyDeviceMigration(t *testing.T) {
	h := &Handler{configFilePath: filepath.Join(t.TempDir(), "config.yaml")}
	legacy := zaiStartCredential{Token: "existing-session", Device: strings.Repeat("ab", 32)}
	if err := h.writeZAIStartCredential("key", legacy); err != nil {
		t.Fatal(err)
	}
	migrated, err := h.loadZAIStartCredential("key")
	if err != nil {
		t.Fatal(err)
	}
	device, err := uuid.Parse(migrated.Device)
	if err != nil || device.Version() != 4 || device.Variant() != uuid.RFC4122 {
		t.Fatalf("invalid migrated device: %s", migrated.Device)
	}
	if migrated.Token != legacy.Token {
		t.Fatal("session token changed during migration")
	}
	reloaded, err := h.loadZAIStartCredential("key")
	if err != nil || reloaded != migrated {
		t.Fatal("migration did not persist")
	}
}
