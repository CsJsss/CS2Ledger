package httpclient

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryAfterAndIsolation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for value, want := range map[string]time.Duration{"120": 2 * time.Minute, now.Add(time.Minute).Format(http.TimeFormat): time.Minute, "": 30 * time.Second, "invalid": 30 * time.Second} {
		if got := retryAfter(value, now); got != want {
			t.Errorf("%s got %s", value, got)
		}
	}
	key := cooldownKey{origin: "test", path: "orders"}
	other := key
	other.account[0] = 1
	next := key
	next.path = "inventory"
	if key.check(now, time.Minute) == nil || key.check(now.Add(time.Second), 0) == nil || other.check(now, 0) != nil || next.check(now, 0) != nil || key.check(now.Add(time.Minute), 0) != nil {
		t.Fatal("incorrect throttle window or scope")
	}
}
