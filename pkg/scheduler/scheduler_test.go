package scheduler

import (
	"errors"
	"testing"
)

// Format notifikasi harus identik dengan services/prayerNotificationService.js.
func TestFormatPrayerMessageMatchesLegacy(t *testing.T) {
	cases := map[string]string{
		"Fajr":    "🌅 Waktu shalat *Subuh* telah tiba\n\nKota: Jakarta\nWaktu: 04:32 WIB",
		"Dhuhr":   "☀️ Waktu shalat *Dzuhur* telah tiba\n\nKota: Jakarta\nWaktu: 11:58 WIB",
		"Asr":     "🌤️ Waktu shalat *Ashar* telah tiba\n\nKota: Jakarta\nWaktu: 15:12 WIB",
		"Maghrib": "🌆 Waktu shalat *Maghrib* telah tiba\n\nKota: Jakarta\nWaktu: 17:55 WIB",
		"Isha":    "🌙 Waktu shalat *Isya* telah tiba\n\nKota: Jakarta\nWaktu: 19:08 WIB",
	}

	times := map[string]string{
		"Fajr": "04:32", "Dhuhr": "11:58", "Asr": "15:12", "Maghrib": "17:55", "Isha": "19:08",
	}

	for prayer, want := range cases {
		if got := formatPrayerMessage(prayer, "Jakarta", times[prayer]); got != want {
			t.Errorf("%s:\n got %q\nwant %q", prayer, got, want)
		}
	}
}

func TestMinutesDiffAndCatchUp(t *testing.T) {
	if got := minutesDiff("12:05", "11:58"); got != 7 {
		t.Errorf("minutesDiff = %d, want 7", got)
	}
	if got := minutesDiff("11:50", "11:58"); got != -8 {
		t.Errorf("minutesDiff = %d, want -8", got)
	}
	if got := minutesDiff("xx", "11:58"); got != 999 {
		t.Errorf("minutesDiff invalid = %d, want 999", got)
	}
}

func TestIsPermanentSendError(t *testing.T) {
	permanent := []string{
		"failed to get group members: you're not participating in that group",
		"item-not-found",
	}
	for _, msg := range permanent {
		if !isPermanentSendError(errors.New(msg)) {
			t.Errorf("expected permanent error for %q", msg)
		}
	}

	transient := []string{
		"client not connected",
		"read tcp: connection reset by peer",
	}
	for _, msg := range transient {
		if isPermanentSendError(errors.New(msg)) {
			t.Errorf("expected transient error for %q", msg)
		}
	}
}
