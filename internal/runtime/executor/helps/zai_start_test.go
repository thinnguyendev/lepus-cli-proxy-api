package helps

import (
	"net/http/httptest"
	"testing"
)

func TestZAIConcurrencyHeaderStaysOnLoopback(t *testing.T) {
	for _, tc := range []struct {
		url      string
		expected string
	}{{"http://127.0.0.1:8318/anthropic/v1/messages", "3"}, {"https://api.anthropic.com/v1/messages", ""}} {
		r := httptest.NewRequest("POST", tc.url, nil)
		r.Header.Set("X-Device-Mid", "device")
		ApplyZAIStartConcurrency(r, 3)
		if got := r.Header.Get("X-ZCode-Account-Concurrency"); got != tc.expected {
			t.Fatalf("header %q != %q", got, tc.expected)
		}
	}
}
