package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func TestAPIKeyAuthFailClosedWhenUnset(t *testing.T) {
	t.Setenv("WA_API_KEY", "")
	rec := httptest.NewRecorder()
	apiKeyAuth(okHandler()).ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("tanpa WA_API_KEY harus 503, dapat %d", rec.Code)
	}
}

func TestAPIKeyAuthRejectsMissingAndWrongKey(t *testing.T) {
	t.Setenv("WA_API_KEY", "test-secret-key")
	for _, header := range []string{"", "wrong-key"} {
		req := httptest.NewRequest("GET", "/health", nil)
		if header != "" {
			req.Header.Set("X-API-Key", header)
		}
		rec := httptest.NewRecorder()
		apiKeyAuth(okHandler()).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("key %q harus 401, dapat %d", header, rec.Code)
		}
	}
}

func TestAPIKeyAuthAcceptsHeaderAndBearer(t *testing.T) {
	t.Setenv("WA_API_KEY", "test-secret-key")
	for _, set := range []func(*http.Request){
		func(r *http.Request) { r.Header.Set("X-API-Key", "test-secret-key") },
		func(r *http.Request) { r.Header.Set("Authorization", "Bearer test-secret-key") },
	} {
		req := httptest.NewRequest("GET", "/health", nil)
		set(req)
		rec := httptest.NewRecorder()
		apiKeyAuth(okHandler()).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("key benar harus 200, dapat %d", rec.Code)
		}
	}
}

func TestIPRateLimiter(t *testing.T) {
	l := newIPRateLimiter(2, time.Minute)
	now := time.Now()
	if !l.allow("1.2.3.4", now) || !l.allow("1.2.3.4", now) {
		t.Fatal("dua request pertama harus lolos")
	}
	if l.allow("1.2.3.4", now) {
		t.Fatal("request ketiga dalam window harus ditolak")
	}
	if !l.allow("5.6.7.8", now) {
		t.Fatal("IP lain tidak boleh ikut terblokir")
	}
	if !l.allow("1.2.3.4", now.Add(2*time.Minute)) {
		t.Fatal("setelah window lewat harus lolos lagi")
	}
}
