package subscriber

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestToJIDNormalizesLegacySuffixes(t *testing.T) {
	cases := map[string]string{
		"628123456789@c.us":           "628123456789@s.whatsapp.net",
		"628123456789@s.whatsapp.net": "628123456789@s.whatsapp.net",
		"628123456789":                "628123456789@s.whatsapp.net",
		"120363000000000000@g.us":     "120363000000000000@g.us",
	}
	for in, want := range cases {
		if got := ToJID(in); got != want {
			t.Errorf("ToJID(%q) = %q, want %q", in, got, want)
		}
	}
}

// Data lama versi whatsapp-web.js memakai @c.us: harus termigrasi dan tetap
// bisa ditemukan untuk cek langganan, unsubscribe, dan pengiriman notifikasi.
func TestLegacyCusSubscriberMigration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "prayerSubscribers.json")
	legacy := `{
  "subscribers": [
    {"phoneNumber": "628111222333@c.us", "city": "Bogor", "subscribedAt": "2026-01-01T00:00:00.000Z", "active": true}
  ],
  "sentNotifications": [],
  "cache": {}
}`
	if err := os.WriteFile(dbPath, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}

	m := NewManager(dbPath)

	if got := m.ListByPhone("628111222333@s.whatsapp.net"); len(got) != 1 {
		t.Fatalf("subscriber @c.us tidak terdeteksi, dapat %d", len(got))
	}

	ok, msg := m.Add("628111222333@s.whatsapp.net", "bogor", "default")
	if ok {
		t.Error("duplikat langganan legacy seharusnya ditolak")
	}
	_ = msg

	ok, msg = m.Remove("628111222333@s.whatsapp.net", "Bogor")
	if !ok {
		t.Fatalf("gagal unsubscribe subscriber legacy: %s", msg)
	}
	if got := m.ListByPhone("628111222333"); len(got) != 0 {
		t.Errorf("subscriber masih tersisa setelah unsubscribe: %d", len(got))
	}
}

func TestSentNotificationMarker(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "prayerSubscribers.json")
	m := NewManager(dbPath)

	key := "628111222333_bogor_Fajr_" + time.Now().Format("2006-01-02")
	if m.WasSent(key) {
		t.Fatal("penanda belum pernah ditulis")
	}
	if err := m.MarkSent(key); err != nil {
		t.Fatal(err)
	}
	if !m.WasSent(key) {
		t.Fatal("penanda tidak tersimpan (tidak persisten antar restart)")
	}
}
