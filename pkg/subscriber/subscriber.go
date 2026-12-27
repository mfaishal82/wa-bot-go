package subscriber

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CacheEntry menyimpan cache jadwal sholat harian (parity: db.cache legacy).
type CacheEntry struct {
	Data      json.RawMessage `json:"data"`
	Timestamp string          `json:"timestamp"`
}

type Subscriber struct {
	PhoneNumber  string `json:"phoneNumber"`
	City         string `json:"city"`
	AccountID    string `json:"accountId,omitempty"`
	SubscribedAt string `json:"subscribedAt"`
	Active       bool   `json:"active"`
}

type SubscriberDB struct {
	Subscribers         []Subscriber          `json:"subscribers"`
	SentNotifications   []string              `json:"sentNotifications"`
	FailedNotifications []string              `json:"failedNotifications,omitempty"`
	Cache               map[string]CacheEntry `json:"cache"`
}

type Manager struct {
	dbPath string
	mu     sync.RWMutex
}

func NewManager(dbPath string) *Manager {
	if dbPath == "" {
		dbPath = "data/prayerSubscribers.json"
	}
	_ = os.MkdirAll(filepath.Dir(dbPath), 0755)
	return &Manager{dbPath: dbPath}
}

// NormalizePhone membuang sufiks JID apa pun (@c.us, @s.whatsapp.net, @g.us).
func NormalizePhone(value string) string {
	v := strings.TrimSpace(value)
	if i := strings.Index(v, "@"); i > 0 {
		return v[:i]
	}
	return v
}

// IsGroup melaporkan apakah nomor tersimpan berupa JID grup.
func IsGroup(value string) bool {
	return strings.HasSuffix(strings.TrimSpace(value), "@g.us")
}

// ToJID mengubah nomor/ID tersimpan menjadi JID whatsmeow yang valid.
// Entri lama dari whatsapp-web.js memakai @c.us — harus dipetakan ke @s.whatsapp.net.
func ToJID(value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if strings.HasSuffix(v, "@g.us") {
		return NormalizePhone(v) + "@g.us"
	}
	return NormalizePhone(v) + "@s.whatsapp.net"
}

func normalizeStored(sub Subscriber) Subscriber {
	sub.PhoneNumber = ToJID(sub.PhoneNumber)
	return sub
}

func (m *Manager) Read() (*SubscriberDB, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := os.ReadFile(m.dbPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &SubscriberDB{
				Subscribers:       []Subscriber{},
				SentNotifications: []string{},
				Cache:             map[string]CacheEntry{},
			}, nil
		}
		return nil, err
	}

	var db SubscriberDB
	if err := json.Unmarshal(data, &db); err != nil {
		return nil, err
	}
	if db.Cache == nil {
		db.Cache = map[string]CacheEntry{}
	}
	if db.SentNotifications == nil {
		db.SentNotifications = []string{}
	}
	if db.FailedNotifications == nil {
		db.FailedNotifications = []string{}
	}
	if db.Subscribers == nil {
		db.Subscribers = []Subscriber{}
	}

	// Migrasi in-memory: entri @c.us dari versi wwebjs diubah ke @s.whatsapp.net.
	for i := range db.Subscribers {
		db.Subscribers[i] = normalizeStored(db.Subscribers[i])
	}

	return &db, nil
}

func (m *Manager) Save(db *SubscriberDB) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if db.Cache == nil {
		db.Cache = map[string]CacheEntry{}
	}
	if db.SentNotifications == nil {
		db.SentNotifications = []string{}
	}
	for i := range db.Subscribers {
		db.Subscribers[i] = normalizeStored(db.Subscribers[i])
	}

	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}

	tmpFile := m.dbPath + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpFile, m.dbPath)
}

func (m *Manager) Add(phoneNumber, city, accountID string) (bool, string) {
	if NormalizePhone(phoneNumber) == "" || strings.TrimSpace(city) == "" {
		return false, "Nomor telepon dan nama kota tidak boleh kosong"
	}

	db, err := m.Read()
	if err != nil {
		return false, fmt.Sprintf("Gagal membaca database: %v", err)
	}

	cleanPhone := NormalizePhone(phoneNumber)
	normCity := strings.ToLower(strings.TrimSpace(city))

	for _, s := range db.Subscribers {
		if NormalizePhone(s.PhoneNumber) == cleanPhone && strings.ToLower(s.City) == normCity {
			return false, fmt.Sprintf("Anda sudah pernah berlangganan notifikasi shalat untuk kota/wilayah *%s*", city)
		}
	}

	if accountID == "" {
		accountID = "default"
	}

	db.Subscribers = append(db.Subscribers, Subscriber{
		PhoneNumber:  ToJID(phoneNumber),
		City:         strings.TrimSpace(city),
		AccountID:    accountID,
		SubscribedAt: time.Now().Format(time.RFC3339),
		Active:       true,
	})

	if err := m.Save(db); err != nil {
		return false, "Gagal menyimpan subscriber baru"
	}

	return true, fmt.Sprintf("Berhasil berlangganan notifikasi shalat untuk kota/wilayah *%s*", city)
}

func (m *Manager) Remove(phoneNumber, city string) (bool, string) {
	db, err := m.Read()
	if err != nil {
		return false, "Gagal membaca database"
	}

	cleanPhone := NormalizePhone(phoneNumber)
	normCity := strings.ToLower(strings.TrimSpace(city))

	initialCount := len(db.Subscribers)
	filtered := make([]Subscriber, 0, len(db.Subscribers))
	for _, s := range db.Subscribers {
		if NormalizePhone(s.PhoneNumber) == cleanPhone && (normCity == "" || strings.ToLower(s.City) == normCity) {
			continue
		}
		filtered = append(filtered, s)
	}

	if len(filtered) == initialCount {
		return false, fmt.Sprintf("Tidak ditemukan langganan untuk kota/wilayah *%s*", city)
	}

	db.Subscribers = filtered
	if err := m.Save(db); err != nil {
		return false, "Gagal menyimpan perubahan langganan"
	}

	return true, fmt.Sprintf("Berhasil berhenti berlangganan notifikasi shalat untuk kota/wilayah *%s*", city)
}

// ListByPhone mengembalikan langganan aktif milik satu nomor.
func (m *Manager) ListByPhone(phoneNumber string) []Subscriber {
	db, err := m.Read()
	if err != nil {
		return nil
	}
	clean := NormalizePhone(phoneNumber)
	var out []Subscriber
	for _, s := range db.Subscribers {
		if s.Active && NormalizePhone(s.PhoneNumber) == clean {
			out = append(out, s)
		}
	}
	return out
}

// ActiveSubscribers mengembalikan seluruh langganan aktif.
func (m *Manager) ActiveSubscribers() []Subscriber {
	db, err := m.Read()
	if err != nil {
		return nil
	}
	var out []Subscriber
	for _, s := range db.Subscribers {
		if s.Active {
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------- dedupe & cache

// WasSent memeriksa apakah notifikasi untuk kunci ini sudah dikirim.
func (m *Manager) WasSent(key string) bool {
	db, err := m.Read()
	if err != nil {
		return false
	}
	return containsKey(db.SentNotifications, key)
}

// WasFailed memeriksa apakah notifikasi untuk kunci ini sudah dinyatakan gagal
// permanen (mis. akun bot bukan lagi anggota grup) pada hari yang sama.
func (m *Manager) WasFailed(key string) bool {
	db, err := m.Read()
	if err != nil {
		return false
	}
	return containsKey(db.FailedNotifications, key)
}

func containsKey(list []string, key string) bool {
	for _, k := range list {
		if k == key {
			return true
		}
	}
	return false
}

// pruneOlderThan membuang penanda yang lebih tua dari 7 hari.
func pruneOlderThan(list []string) []string {
	cutoff := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	kept := list[:0]
	for _, k := range list {
		parts := strings.Split(k, "_")
		date := parts[len(parts)-1]
		if date >= cutoff {
			kept = append(kept, k)
		}
	}
	return kept
}

// MarkFailed menyimpan penanda gagal permanen agar scheduler berhenti mencoba
// ulang setiap menit sampai menit toleransi habis.
func (m *Manager) MarkFailed(key string) error {
	db, err := m.Read()
	if err != nil {
		return err
	}
	if containsKey(db.FailedNotifications, key) {
		return nil
	}

	db.FailedNotifications = pruneOlderThan(append(db.FailedNotifications, key))
	return m.Save(db)
}

// MarkSent menyimpan penanda kirim dan membersihkan entri lebih dari 7 hari.
func (m *Manager) MarkSent(key string) error {
	db, err := m.Read()
	if err != nil {
		return err
	}

	if containsKey(db.SentNotifications, key) {
		return nil
	}

	db.SentNotifications = pruneOlderThan(append(db.SentNotifications, key))
	return m.Save(db)
}

// GetCache mengambil cache JSON berdasarkan kunci.
func (m *Manager) GetCache(key string) (json.RawMessage, bool) {
	db, err := m.Read()
	if err != nil || db.Cache == nil {
		return nil, false
	}
	entry, ok := db.Cache[key]
	if !ok || len(entry.Data) == 0 {
		return nil, false
	}
	return entry.Data, true
}

// SetCache menyimpan cache JSON berdasarkan kunci.
func (m *Manager) SetCache(key string, data json.RawMessage) error {
	db, err := m.Read()
	if err != nil {
		return err
	}
	if db.Cache == nil {
		db.Cache = map[string]CacheEntry{}
	}
	db.Cache[key] = CacheEntry{Data: data, Timestamp: time.Now().UTC().Format(time.RFC3339)}
	return m.Save(db)
}

// PruneCache membuang cache yang lebih lama dari 7 hari.
func (m *Manager) PruneCache() error {
	db, err := m.Read()
	if err != nil || len(db.Cache) == 0 {
		return err
	}

	cutoff := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	changed := false
	for key := range db.Cache {
		parts := strings.Split(key, "_")
		date := parts[len(parts)-1]
		if len(date) == 10 && date < cutoff {
			delete(db.Cache, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return m.Save(db)
}
