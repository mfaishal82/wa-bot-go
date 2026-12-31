package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// apiKeyAuth mewajibkan header X-API-Key (atau Authorization: Bearer <key>)
// yang cocok dengan env WA_API_KEY. Fail-closed: bila WA_API_KEY belum
// di-set, API menolak semua request (503) daripada terbuka tanpa auth,
// karena API ini bisa mengirim pesan WhatsApp sebagai owner.
func apiKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		expected := strings.TrimSpace(os.Getenv("WA_API_KEY"))
		if expected == "" {
			writeAPIError(w, http.StatusServiceUnavailable, "WA_API_KEY belum dikonfigurasi di server")
			return
		}

		provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if provided == "" {
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				provided = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if provided == "" || !constantTimeEqual(provided, expected) {
			writeAPIError(w, http.StatusUnauthorized, "API key tidak valid")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func constantTimeEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"error":   message,
	})
}

// ipRateLimiter membatasi request per IP (default 60/menit) agar API key
// tidak bisa di-brute-force dan /send-message tidak dipakai spam.
type ipRateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{hits: map[string][]time.Time{}, limit: limit, window: window}
}

func (l *ipRateLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, now)
	return true
}

func (l *ipRateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientIP(r), time.Now()) {
			writeAPIError(w, http.StatusTooManyRequests, "Terlalu banyak request, coba lagi nanti")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP memakai CF-Connecting-IP bila ada (request lewat Cloudflare
// Tunnel selalu dari 127.0.0.1), selain itu alamat remote langsung.
func clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
