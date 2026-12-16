package loadtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchICEAuthorization(t *testing.T) {
	for _, tc := range []struct{ name, key, auth string }{
		{"operator", "test-key", ""},
		{"participant", "", "Bearer test-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TOKEN_API_KEY", tc.key)
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-API-Key") != tc.key || r.Header.Get("Authorization") != tc.auth {
					t.Error("unexpected ICE authorization headers")
				}
				if r.URL.Path != "/ice" || r.URL.Query().Get("identity") != "a&b" || len(r.URL.Query()) != 1 {
					t.Error("unexpected ICE request URL")
				}
				_, _ = w.Write([]byte(`{"iceServers":[{"urls":["stun:example.com"]}]}`))
			})
			srv := httptest.NewServer(handler)
			defer srv.Close()
			servers, err := FetchICE(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", "a&b", "test-token")
			if err != nil || len(servers) != 1 {
				t.Fatalf("fetch failed: %v", err)
			}
		})
	}
}
