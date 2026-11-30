package auth

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestRateLimiterWindow(t *testing.T) {
	l := NewRateLimiter(nil)
	now := time.Unix(1000, 0)
	l.now = func() time.Time { return now }
	h := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) }))
	for i := 0; i < 31; i++ {
		req := httptest.NewRequest("POST", "/v1/auth/challenge", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i < 30 && rec.Code != 202 {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
		if i == 30 && (rec.Code != 429 || rec.Header().Get("Retry-After") != "3600") {
			t.Fatalf("rate limit: %d %v", rec.Code, rec.Header())
		}
	}
	now = now.Add(time.Hour)
	req := httptest.NewRequest("POST", "/v1/auth/challenge", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 202 {
		t.Fatal(rec.Code)
	}
}
func TestRateLimiterTrust(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/auth/challenge", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set("X-Real-IP", "198.51.100.1")
	r.Header.Set("X-Forwarded-For", "203.0.113.1")
	if got := NewRateLimiter(nil).clientIP(r).String(); got != "192.0.2.1" {
		t.Fatal(got)
	}
	l := NewRateLimiter([]netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")})
	if got := l.clientIP(r).String(); got != "198.51.100.1" {
		t.Fatal(got)
	}
	r.Header.Add("X-Real-IP", "203.0.113.1")
	if got := l.clientIP(r).String(); got != "192.0.2.1" {
		t.Fatal(got)
	}
}
func TestRateLimiterGlobalAndBound(t *testing.T) {
	l := NewRateLimiter(nil)
	p := limitPolicy{"challenge", 30, time.Hour, true}
	for i := 0; i < 120; i++ {
		ip := netip.AddrFrom4([4]byte{192, 0, 2, byte(i)})
		if ok, _ := l.allow(ip, p); !ok {
			t.Fatal(i)
		}
	}
	if ok, _ := l.allow(netip.MustParseAddr("198.51.100.1"), p); ok {
		t.Fatal("global budget exceeded")
	}
	l = NewRateLimiter(nil)
	p = limitPolicy{"verify", 60, time.Hour, false}
	for i := 0; i < maxLimitEntries; i++ {
		ip := netip.AddrFrom4([4]byte{10, 0, byte(i / 256), byte(i % 256)})
		if ok, _ := l.allow(ip, p); !ok {
			t.Fatal(i)
		}
	}
	if ok, _ := l.allow(netip.MustParseAddr("198.51.100.1"), p); ok {
		t.Fatal("unbounded entries")
	}
}
