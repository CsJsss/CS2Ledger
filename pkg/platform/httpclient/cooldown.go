package httpclient

import (
	"crypto/sha256"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Share server throttling across short-lived clients without storing credentials.
type cooldownKey struct {
	account              [32]byte
	origin, method, path string
}

var throttled = struct {
	sync.Mutex
	until map[cooldownKey]time.Time
}{until: map[cooldownKey]time.Time{}}

// With429Cooldown opts into returning immediately on 429 and suppressing
// subsequent calls to the same endpoint for the duration of Retry-After.
func With429Cooldown(credential string) Option {
	digest := sha256.Sum256([]byte(credential))
	return func(c *Client) { c.cooldownAccount = &digest }
}

func retryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 && seconds <= math.MaxInt64/int64(time.Second) {
		return time.Duration(seconds) * time.Second
	}
	if until, err := http.ParseTime(value); err == nil && until.After(now) {
		return until.Sub(now)
	}
	return 30 * time.Second
}

func (k cooldownKey) check(now time.Time, wait time.Duration) error {
	throttled.Lock()
	defer throttled.Unlock()
	if wait > 0 {
		for key, end := range throttled.until {
			if !end.After(now) {
				delete(throttled.until, key)
			}
		}
		if end := now.Add(wait); end.After(throttled.until[k]) {
			throttled.until[k] = end
		}
	}
	if end := throttled.until[k]; end.After(now) {
		return fmt.Errorf("HTTP 429 请求过于频繁，请在 %s 后重试", end.Local().Format("2006-01-02 15:04:05"))
	}
	return nil
}
