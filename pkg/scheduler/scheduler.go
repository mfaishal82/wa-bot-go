package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"wa.me-bot/pkg/prayer"
	"wa.me-bot/pkg/subscriber"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// catchUpMinutes meniru toleransi 15 menit pada versi wwebjs agar notifikasi
// tetap terkirim ketika proses telat (sleep/doze, cron delay, API lambat).
const catchUpMinutes = 15

type PrayerScheduler struct {
	clients    map[string]*whatsmeow.Client
	order      []string
	subManager *subscriber.Manager
	mu         sync.Mutex
	lastPrune  time.Time
	attempts   map[string]int
}

// maxSendAttempts membatasi retry untuk error sementara (jaringan, timeout).
// Error permanen (mis. bot bukan anggota grup) langsung ditandai gagal.
const maxSendAttempts = 3

func NewPrayerScheduler(clients map[string]*whatsmeow.Client, order []string, subManager *subscriber.Manager) *PrayerScheduler {
	return &PrayerScheduler{
		clients:    clients,
		order:      order,
		subManager: subManager,
		attempts:   make(map[string]int),
	}
}

// isPermanentSendError mendeteksi kegagalan yang tidak akan pulih dengan retry
// dalam hitungan menit, sehingga tidak perlu dicoba ulang tiap menit.
func isPermanentSendError(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"not participating",
		"not a participant",
		"forbidden",
		"item-not-found",
		"invalid jid",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func (s *PrayerScheduler) noteFailure(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts[key]++
	return s.attempts[key]
}

// Start menjalankan ticker pengecekan tiap menit.
func (s *PrayerScheduler) Start() {
	ticker := time.NewTicker(time.Minute)
	go func() {
		s.checkAndBroadcast()
		for range ticker.C {
			s.checkAndBroadcast()
		}
	}()
	log.Println("✅ Prayer notification scheduler dimulai")
}

func wibLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// formatPrayerMessage identik dengan services/prayerNotificationService.js.
func formatPrayerMessage(prayerName, city, tm string) string {
	var body string
	switch prayerName {
	case "Fajr":
		body = "🌅 Waktu shalat *Subuh* telah tiba"
	case "Dhuhr":
		body = "☀️ Waktu shalat *Dzuhur* telah tiba"
	case "Asr":
		body = "🌤️ Waktu shalat *Ashar* telah tiba"
	case "Maghrib":
		body = "🌆 Waktu shalat *Maghrib* telah tiba"
	case "Isha":
		body = "🌙 Waktu shalat *Isya* telah tiba"
	default:
		return fmt.Sprintf("Waktu shalat telah tiba\n\nKota: %s\nWaktu: %s WIB", city, tm)
	}
	return fmt.Sprintf("%s\n\nKota: %s\nWaktu: %s WIB", body, city, tm)
}

func prayerOrder() []string {
	return []string{"Fajr", "Dhuhr", "Asr", "Maghrib", "Isha"}
}

func scheduleValue(sched *prayer.Schedule, name string) string {
	switch name {
	case "Fajr":
		return sched.Fajr
	case "Dhuhr":
		return sched.Dhuhr
	case "Asr":
		return sched.Asr
	case "Maghrib":
		return sched.Maghrib
	case "Isha":
		return sched.Isha
	}
	return ""
}

// minutesDiff menghitung selisih menit (current - target).
func minutesDiff(current, target string) int {
	ch, cm, ok1 := parseClock(current)
	th, tm, ok2 := parseClock(target)
	if !ok1 || !ok2 {
		return 999
	}
	return (ch*60 + cm) - (th*60 + tm)
}

func parseClock(value string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) < 2 {
		return 0, 0, false
	}
	var h, m int
	if _, err := fmt.Sscanf(parts[0], "%d", &h); err != nil {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &m); err != nil {
		return 0, 0, false
	}
	return h, m, true
}

func (s *PrayerScheduler) checkAndBroadcast() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Scheduler panic: %v", r)
		}
	}()

	subs := s.subManager.ActiveSubscribers()
	if len(subs) == 0 {
		return
	}

	now := time.Now().In(wibLocation())
	currentTime := now.Format("15:04")
	today := now.Format("2006-01-02")

	// Prune cache sekali sehari
	s.mu.Lock()
	if s.lastPrune.Format("2006-01-02") != today {
		s.lastPrune = now
		go func() {
			if err := s.subManager.PruneCache(); err != nil {
				log.Printf("Cache prune failed: %v", err)
			}
		}()
	}
	s.mu.Unlock()

	// Group by kota (case-insensitive)
	type cityGroup struct {
		display string
		subs    []subscriber.Subscriber
	}
	groups := make(map[string]*cityGroup)
	for _, sub := range subs {
		key := strings.ToLower(strings.TrimSpace(sub.City))
		if key == "" {
			continue
		}
		if groups[key] == nil {
			groups[key] = &cityGroup{display: sub.City}
		}
		groups[key].subs = append(groups[key].subs, sub)
	}

	for key, group := range groups {
		displayCity := group.display
		var sched *prayer.Schedule
		cacheKey := fmt.Sprintf("%s_%s", displayCity, today)
		if raw, ok := s.subManager.GetCache(cacheKey); ok {
			var cached prayer.Schedule
			if err := json.Unmarshal(raw, &cached); err == nil {
				sched = &cached
			}
		}
		if sched == nil {
			fetched, err := prayer.GetSchedule(displayCity)
			if err != nil || fetched == nil {
				log.Printf("Gagal mendapatkan jadwal shalat untuk kota/wilayah %s: %v", displayCity, err)
				continue
			}
			sched = fetched
			if payload, err := json.Marshal(fetched); err == nil {
				_ = s.subManager.SetCache(cacheKey, payload)
			}
		}

		for _, name := range prayerOrder() {
			prayerTime := scheduleValue(sched, name)
			if prayerTime == "" {
				continue
			}

			diff := minutesDiff(currentTime, prayerTime)
			if diff < 0 || diff > catchUpMinutes {
				continue
			}

			for _, target := range group.subs {
				chat := subscriber.ToJID(target.PhoneNumber)
				notifyKey := fmt.Sprintf("%s_%s_%s_%s", subscriber.NormalizePhone(target.PhoneNumber), key, name, today)

				if s.subManager.WasSent(notifyKey) || s.subManager.WasFailed(notifyKey) {
					continue
				}

				msg := formatPrayerMessage(name, displayCity, prayerTime)
				if err := s.send(target.AccountID, chat, msg); err != nil {
					if isPermanentSendError(err) {
						log.Printf("⚠️ Notifikasi %s ke %s dilewati: %v — periksa apakah akun bot masih anggota grup/chat tersebut.", name, chat, err)
						if markErr := s.subManager.MarkFailed(notifyKey); markErr != nil {
							log.Printf("Gagal menandai notifikasi gagal (%s): %v", notifyKey, markErr)
						}
						continue
					}

					attempt := s.noteFailure(notifyKey)
					if attempt >= maxSendAttempts {
						log.Printf("❌ Gagal mengirim notifikasi %s ke %s setelah %d percobaan: %v", name, chat, attempt, err)
						if markErr := s.subManager.MarkFailed(notifyKey); markErr != nil {
							log.Printf("Gagal menandai notifikasi gagal (%s): %v", notifyKey, markErr)
						}
						continue
					}

					log.Printf("Gagal mengirim notifikasi ke %s (percobaan %d/%d): %v", chat, attempt, maxSendAttempts, err)
					continue
				}

				if err := s.subManager.MarkSent(notifyKey); err != nil {
					log.Printf("Gagal menandai notifikasi terkirim (%s): %v", notifyKey, err)
				}

				log.Printf("[%s] Notifikasi %s terkirim ke %s untuk kota/wilayah %s (diff: %dm)",
					time.Now().In(wibLocation()).Format("15:04:05"), name, chat, displayCity, diff)
			}
		}
	}
}

func (s *PrayerScheduler) send(accountID, jidStr, text string) error {
	target, err := types.ParseJID(jidStr)
	if err != nil {
		return err
	}

	// Akun pemilik subscriber dicoba lebih dulu, lalu akun lain yang terhubung.
	// Ini mencegah notifikasi gagal hanya karena akun default bukan anggota grup.
	candidates := make([]*whatsmeow.Client, 0, len(s.clients))
	primary := s.clients[accountID]
	if primary != nil {
		candidates = append(candidates, primary)
	}
	for _, id := range s.order {
		c := s.clients[id]
		if c == nil || c == primary {
			continue
		}
		candidates = append(candidates, c)
	}
	if len(candidates) == 0 {
		return fmt.Errorf("tidak ada akun bot yang tersedia")
	}

	var lastErr error
	for _, c := range candidates {
		if !c.IsConnected() {
			lastErr = fmt.Errorf("client not connected")
			continue
		}
		if _, err := c.SendMessage(context.Background(), target, &waProto.Message{
			Conversation: proto.String(text),
		}); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

// RunNow dipakai oleh endpoint uji manual (parity: testSendNotification).
func (s *PrayerScheduler) RunNow(prayerName string) error {
	if prayerName == "" {
		prayerName = "Dhuhr"
	}

	subs := s.subManager.ActiveSubscribers()
	if len(subs) == 0 {
		return fmt.Errorf("Tidak ada subscriber untuk test")
	}

	seen := make(map[string]bool)
	for _, sub := range subs {
		city := strings.TrimSpace(sub.City)
		if city == "" || seen[strings.ToLower(city)] {
			continue
		}
		seen[strings.ToLower(city)] = true

		sched, err := prayer.GetSchedule(city)
		if err != nil || sched == nil {
			log.Printf("❌ [TEST] Gagal mendapatkan jadwal shalat untuk %s", city)
			continue
		}

		msg := formatPrayerMessage(prayerName, city, scheduleValue(sched, prayerName))
		for _, target := range subs {
			if !strings.EqualFold(strings.TrimSpace(target.City), city) {
				continue
			}
			chat := subscriber.ToJID(target.PhoneNumber)
			if err := s.send(target.AccountID, chat, msg); err != nil {
				log.Printf("❌ [TEST] Gagal mengirim notifikasi ke %s: %v", chat, err)
				continue
			}
			log.Printf("✅ [TEST] Notifikasi %s terkirim ke %s untuk %s", prayerName, chat, city)
		}
	}

	return nil
}
