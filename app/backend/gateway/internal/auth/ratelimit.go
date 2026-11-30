package auth

import (
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RateLimiter is a bounded, process-local fixed-window limiter. Identity still
// enforces persistent per-address and per-challenge limits independently.
type RateLimiter struct {
	mu          sync.Mutex
	entries     map[limitKey]limitWindow
	nextCleanup time.Time
	trusted     []netip.Prefix
	now         func() time.Time
}
type limitKey struct {
	scope string
	ip    netip.Addr
}
type limitWindow struct {
	count int
	until time.Time
}
type limitPolicy struct {
	scope     string
	max       int
	duration  time.Duration
	sendsMail bool
}

const maxLimitEntries = 10000

func NewRateLimiter(trusted []netip.Prefix) *RateLimiter {
	return &RateLimiter{entries: make(map[limitKey]limitWindow), trusted: append([]netip.Prefix(nil), trusted...), now: time.Now}
}

func policyFor(r *http.Request) (limitPolicy, bool) {
	if r.Method != http.MethodPost {
		return limitPolicy{}, false
	}
	switch r.URL.Path {
	case "/v1/auth/challenge":
		return limitPolicy{"challenge", 30, time.Hour, true}, true
	case "/v1/auth/verify":
		return limitPolicy{"verify", 60, time.Hour, false}, true
	case "/v1/auth/refresh", "/v1/auth/logout":
		return limitPolicy{"sessions", 60, time.Minute, false}, true
	case "/v1/users/me/email-change", "/v1/users/me/email-change/authorize", "/v1/users/me/email-change/confirm":
		return limitPolicy{"email-change", 10, time.Hour, true}, true
	default:
		return limitPolicy{}, false
	}
}

// Only trust the single X-Real-IP value from explicitly trusted immediate
// peers. Configure that proxy to overwrite the header, never append to it.
func (l *RateLimiter) clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	} // all malformed peers share a bucket
	peer = peer.Unmap().WithZone("")
	for _, prefix := range l.trusted {
		if !prefix.Contains(peer) {
			continue
		}
		values := r.Header.Values("X-Real-IP")
		if len(values) != 1 {
			break
		}
		ip, err := netip.ParseAddr(strings.TrimSpace(values[0]))
		if err == nil && ip.Zone() == "" {
			return ip.Unmap()
		}
		break
	}
	return peer
}

// Check local and overall delivery limits together. Rejected local requests do
// not spend the global mail budget. Count accepted requests, not SMTP success.
func (l *RateLimiter) allow(ip netip.Addr, p limitPolicy) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextCleanup) {
		for key, window := range l.entries {
			if !now.Before(window.until) {
				delete(l.entries, key)
			}
		}
		l.nextCleanup = now.Add(time.Minute)
	}
	key := limitKey{p.scope, ip}
	global := limitKey{scope: "global-mail"}
	window := l.entries[key]
	if !now.Before(window.until) {
		window = limitWindow{until: now.Add(p.duration)}
	}
	if window.count >= p.max {
		return false, window.until.Sub(now)
	}
	overall := l.entries[global]
	if !now.Before(overall.until) {
		overall = limitWindow{until: now.Add(time.Hour)}
	}
	if p.sendsMail && overall.count >= 120 {
		return false, overall.until.Sub(now)
	}
	needed := 0
	if _, ok := l.entries[key]; !ok {
		needed++
	}
	if p.sendsMail {
		if _, ok := l.entries[global]; !ok {
			needed++
		}
	}
	if len(l.entries)+needed > maxLimitEntries {
		return false, time.Minute
	}
	window.count++
	l.entries[key] = window
	if p.sendsMail {
		overall.count++
		l.entries[global] = overall
	}
	return true, 0
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Limit the size of authentication and account-management requests.
		if strings.HasPrefix(r.URL.Path, "/v1/auth/") || strings.HasPrefix(r.URL.Path, "/v1/users/me") {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			}
		}
		p, ok := policyFor(r)
		if ok {
			allowed, retry := l.allow(l.clientIP(r), p)
			if !allowed {
				seconds := int((retry + time.Second - 1) / time.Second)
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]any{"status": 429, "title": "Too Many Requests", "detail": "too many requests, try again later"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
