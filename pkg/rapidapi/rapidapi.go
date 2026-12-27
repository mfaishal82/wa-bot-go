package rapidapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// HTTPError membawa status code agar handler bisa membedakan 429 dari error lain.
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

// ErrAllKeysExhausted menandai semua key kena rate limit.
var ErrAllKeysExhausted = errors.New("all RapidAPI keys exhausted (429)")

type KeyManager struct {
	keys []string
}

// keyNames mengembalikan pasangan nama env yang diterima (huruf kecil & besar),
// karena .env versi wwebjs memakai RAPIDAPI_KEY sedangkan versi Go memakai rapid_api_key.
func keyNames(index int) []string {
	if index <= 1 {
		return []string{"rapid_api_key", "RAPIDAPI_KEY"}
	}
	return []string{
		fmt.Sprintf("rapid_api_key%d", index),
		fmt.Sprintf("RAPIDAPI_KEY%d", index),
	}
}

func firstEnvValue(names []string) (string, string) {
	for _, n := range names {
		if v := strings.TrimSpace(os.Getenv(n)); v != "" {
			return v, n
		}
	}
	return "", ""
}

func NewKeyManager() *KeyManager {
	var keys []string
	seen := map[string]bool{}
	for i := 1; i <= 20; i++ {
		if v, _ := firstEnvValue(keyNames(i)); v != "" && !seen[v] {
			seen[v] = true
			keys = append(keys, v)
		}
	}
	return &KeyManager{keys: keys}
}

// Names mengembalikan nama variabel environment (bukan nilai key) untuk monitoring.
func (km *KeyManager) Names() []string {
	names := make([]string, 0, len(km.keys))
	for i := 1; i <= 20; i++ {
		if _, n := firstEnvValue(keyNames(i)); n != "" {
			names = append(names, n)
		}
	}
	return names
}

func (km *KeyManager) DoRequestWithRotation(method, reqURL string, headers map[string]string, body []byte) ([]byte, error) {
	if len(km.keys) == 0 {
		return nil, fmt.Errorf("no RapidAPI keys found in environment")
	}

	// 45 detik: API fallback Auto download all in one bisa menunggu
	// sampai ~30 detik di sisi server sebelum menjawab.
	client := &http.Client{Timeout: 45 * time.Second}
	var lastErr error
	allRateLimited := true

	for idx, key := range km.keys {
		var bodyReader io.Reader
		if len(body) > 0 {
			bodyReader = bytes.NewReader(body)
		}

		req, err := http.NewRequest(method, reqURL, bodyReader)
		if err != nil {
			return nil, err
		}

		for k, v := range headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("x-rapidapi-key", key)

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			allRateLimited = false
			continue
		}

		respBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == 429 {
			log.Printf("⚠️ Rate limit reached on RapidAPI key #%d, switching...", idx+1)
			lastErr = &HTTPError{StatusCode: 429, Body: "rate limit exceeded"}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return respBody, nil
		}

		// 403 dari gateway RapidAPI biasanya "not subscribed" untuk akun
		// key ini; key lain mungkin sudah subscribe, jadi coba key berikutnya.
		if resp.StatusCode == 403 {
			log.Printf("⚠️ RapidAPI key #%d ditolak (403), switching...", idx+1)
			lastErr = &HTTPError{StatusCode: 403, Body: string(respBody)}
			allRateLimited = false
			continue
		}

		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: string(respBody)}
	}

	if allRateLimited && lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrAllKeysExhausted, lastErr)
	}
	return nil, fmt.Errorf("all RapidAPI keys failed: %v", lastErr)
}
