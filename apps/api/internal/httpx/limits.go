package httpx

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// A single-process fixed window. Bound memory even for arbitrary user input.
// Reserve before doing expensive work, then refund successful password attempts.
type Limits struct {
	mu      sync.Mutex
	windows map[[32]byte]*window
	sweep   time.Time
	now     func() time.Time
}
type window struct {
	used  int
	until time.Time
}

func NewLimits() *Limits { return &Limits{windows: make(map[[32]byte]*window), now: time.Now} }

func (l *Limits) Reserve(scope, key string, max int, period time.Duration) (func(), error) {
	digest := sha256.Sum256([]byte(scope + "\x00" + key))
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.sweep) {
		for k, v := range l.windows {
			if !now.Before(v.until) {
				delete(l.windows, k)
			}
		}
		l.sweep = now.Add(time.Minute)
	}
	v := l.windows[digest]
	if v == nil || !now.Before(v.until) {
		if v == nil && len(l.windows) >= 50000 {
			return nil, limited(scope, l.sweep.Sub(now))
		}
		v = &window{until: now.Add(period)}
		l.windows[digest] = v
	}
	if v.used >= max {
		return nil, limited(scope, v.until.Sub(now))
	}
	v.used++
	return func() { l.mu.Lock(); defer l.mu.Unlock(); v.used-- }, nil
}

func limited(scope string, wait time.Duration) error {
	slog.Warn("request throttled", "scope", scope)
	return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "Too many attempts. Please try again later.", RetryAfter: int(math.Ceil(wait.Seconds()))}
}

const ipKey ctxKey = 1

func ClientIP(ctx context.Context) string { ip, _ := ctx.Value(ipKey).(string); return ip }

// Walk the chain from the trusted end. Ignore all forwarding headers from a
// direct client, including X-Real-IP and untrusted prefixes of the chain.
func ClientAddress(trusted []netip.Prefix) func(http.Handler) http.Handler {
	isProxy := func(ip netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}
			ip, _ := netip.ParseAddr(host)
			ip = ip.Unmap()
			if isProxy(ip) {
				chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
				for i := len(chain) - 1; i >= 0 && isProxy(ip); i-- {
					prev, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
					if err != nil {
						break
					}
					ip = prev.Unmap()
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ipKey, ip.String())))
		})
	}
}

func (l *Limits) ByIP(scope string, max int, period time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := l.Reserve(scope, ClientIP(r.Context()), max, period); err != nil {
				Fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
