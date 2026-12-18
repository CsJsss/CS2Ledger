package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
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
