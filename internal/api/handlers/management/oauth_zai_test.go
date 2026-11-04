package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZAIPlanKeyExchange(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "create", true: "reuse"}[existing], func(t *testing.T) {
			created := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != "/api/auth/z/login" && r.Header.Get("Authorization") != "Bearer business" {
					t.Error("missing business authorization")
				}
				switch {
				case r.URL.Path == "/api/auth/z/login":
					_, _ = w.Write([]byte(`{"code":200,"data":{"access_token":"business"}}`))
				case strings.HasSuffix(r.URL.Path, "getCustomerInfo"):
					_, _ = w.Write([]byte(`{"code":200,"data":{"organizations":[{"organizationId":"org","projects":[{"projectId":"team","projectType":"2"},{"projectId":"personal","projectType":"1"}]}]}}`))
				case strings.HasSuffix(r.URL.Path, "/copy/key"):
					_, _ = w.Write([]byte(`{"code":200,"data":{"secretKey":"secret"}}`))
				case strings.HasSuffix(r.URL.Path, "/personal/api_keys") && r.Method == "POST":
					created = true
					_, _ = w.Write([]byte(`{"code":200,"data":{"apiKey":"key"}}`))
				case strings.HasSuffix(r.URL.Path, "/personal/api_keys"):
					if existing {
						_, _ = w.Write([]byte(`{"code":200,"data":[{"name":"zcode-api-key","apiKey":"key"}]}`))
					} else {
						_, _ = w.Write([]byte(`{"code":200,"data":[]}`))
					}
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			z := zaiClient{client: srv.Client(), business: srv.URL}
			key, err := z.planKey(context.Background(), "oauth")
			if err != nil || key != "key.secret" {
				t.Fatalf("key=%q err=%v", key, err)
			}
			if created == existing {
				t.Fatalf("created=%v existing=%v", created, existing)
			}
		})
	}
}
func TestZAIRequestRejectsBusinessErrorWithoutLeakingSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":401,"msg":"private-token","data":{}}`))
	}))
	defer srv.Close()
	var out map[string]any
	err := (zaiClient{client: srv.Client()}).request(context.Background(), "GET", srv.URL, "", nil, &out)
	if err == nil || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("unsafe error: %v", err)
	}
}
func TestZAILocationRejectsTeamOnly(t *testing.T) {
	_, _, err := zaiLocation([]zaiOrganization{{ID: "org", Projects: []zaiProject{{ID: "team", Type: []byte(`"2"`)}}}})
	if err == nil {
		t.Fatal("expected team-only rejection")
	}
}
