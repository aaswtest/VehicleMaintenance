package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimitWindowAndTrustedProxy(t *testing.T) {
	l := NewLimits()
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }
	h := ClientAddress([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})(l.ByIP("test", 1, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ClientIP(r.Context()) != "192.0.2.8" {
			t.Errorf("wrong client %s", ClientIP(r.Context()))
		}
		w.WriteHeader(204)
	})))
	call := func(peer, chain string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = peer + ":1234"
		r.Header.Set("X-Forwarded-For", chain)
		r.Header.Set("X-Real-IP", "192.0.2.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if call("192.0.2.8", "192.0.2.2").Code != 204 {
		t.Fatal("first request blocked")
	}
	now = now.Add(10 * time.Second)
	w := call("10.1.2.3", "192.0.2.2, 192.0.2.8, 10.1.2.4")
	if w.Code != 429 || w.Header().Get("Retry-After") != "50" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	now = now.Add(50 * time.Second)
	if call("192.0.2.8", "").Code != 204 {
		t.Fatal("window did not expire")
	}
}

func TestConcurrentReservations(t *testing.T) {
	l := NewLimits()
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for range 20 {
		wg.Go(func() {
			if _, err := l.Reserve("login", "user", 5, time.Minute); err == nil {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 5 {
		t.Fatal(accepted.Load())
	}
}
