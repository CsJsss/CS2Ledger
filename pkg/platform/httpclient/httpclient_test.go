package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDoRequestNoRetrySendsOneWrite(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	c := New(WithBaseURL(server.URL), WithRetry(3))
	status, _, err := c.DoRequestNoRetry(context.Background(), http.MethodPost, "/write", nil, []byte(`{}`), nil)
	if err != nil || status != http.StatusInternalServerError || calls != 1 {
		t.Fatalf("non-idempotent write must be sent once: status=%d calls=%d err=%v", status, calls, err)
	}
}

func TestPlatformRequestsRejectRedirects(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
	}{
		{"read", http.StatusFound},
		{"write", http.StatusTemporaryRedirect},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/start" {
					http.Redirect(w, r, "/target?private=example", tc.code)
				}
			}))
			defer srv.Close()
			client := New(WithBaseURL(srv.URL))
			do, method := client.DoRequest, http.MethodGet
			if tc.name == "write" {
				do, method = client.DoRequestNoRetry, http.MethodPost
			}
			status, body, err := do(t.Context(), method, "/start", nil, []byte("{}"), http.Header{"ApiToken": {"example"}})
			if status != tc.code || err == nil || len(body) != 0 || strings.Contains(err.Error(), "private") || calls.Load() != 1 {
				t.Fatalf("status=%d calls=%d err=%v", status, calls.Load(), err)
			}
		})
	}
}
