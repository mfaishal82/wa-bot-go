package subscriber

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSubscriberManager(t *testing.T) {
	// t.TempDir() dipakai agar tes juga jalan di Termux/Android (tidak ada /tmp).
	testDBPath := filepath.Join(t.TempDir(), "test_subscribers.json")
	defer os.Remove(testDBPath)

	m := NewManager(testDBPath)

	// Test Add
	ok, msg := m.Add("628123456789@s.whatsapp.net", "Bogor", "default")
	if !ok {
		t.Fatalf("Failed to add subscriber: %s", msg)
	}

	// Test Duplicate prevention
	okDup, _ := m.Add("628123456789@s.whatsapp.net", "bogor", "default")
	if okDup {
		t.Errorf("Expected duplicate rejection, but got success")
	}

	// Test Read
	db, err := m.Read()
	if err != nil || len(db.Subscribers) != 1 {
		t.Fatalf("Expected 1 subscriber, got %d (err: %v)", len(db.Subscribers), err)
	}

	// Test Remove
	okRem, msgRem := m.Remove("628123456789@s.whatsapp.net", "Bogor")
	if !okRem {
		t.Fatalf("Failed to remove subscriber: %s", msgRem)
	}

	dbAfter, _ := m.Read()
	if len(dbAfter.Subscribers) != 0 {
		t.Errorf("Expected 0 subscribers after removal, got %d", len(dbAfter.Subscribers))
	}
}

// Penanda gagal harus menghentikan retry tanpa menandai notifikasi sebagai terkirim.
func TestFailedMarkerIsSeparateFromSent(t *testing.T) {
	testDBPath := filepath.Join(t.TempDir(), "test_failed_marker.json")
	m := NewManager(testDBPath)

	key := "120363000000000000@g.us_Bogor_Dhuhr_" + time.Now().Format("2006-01-02")
	if m.WasFailed(key) {
		t.Fatalf("fresh DB should not report failure")
	}
	if err := m.MarkFailed(key); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	if !m.WasFailed(key) {
		t.Errorf("expected WasFailed true after MarkFailed")
	}
	if m.WasSent(key) {
		t.Errorf("MarkFailed must not mark the notification as sent")
	}

	// Idempotent: menandai dua kali tidak boleh menggandakan entri.
	if err := m.MarkFailed(key); err != nil {
		t.Fatalf("MarkFailed second call: %v", err)
	}
	db, err := m.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(db.FailedNotifications) != 1 {
		t.Errorf("FailedNotifications = %v, want exactly 1 entry", db.FailedNotifications)
	}
}
