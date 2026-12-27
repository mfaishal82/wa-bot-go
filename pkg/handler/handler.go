package handler

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"wa.me-bot/pkg/prayer"
	"wa.me-bot/pkg/rapidapi"
	"wa.me-bot/pkg/subscriber"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// debugGroup mengaktifkan log diagnostik pesan grup (WA_DEBUG_GROUP=1) supaya
// terlihat apakah perintah di grup sampai ke handler atau diabaikan karena
// mention tidak mengarah ke akun bot.
var debugGroup = os.Getenv("WA_DEBUG_GROUP") == "1"

// groupFallbackAccount menandai satu akun yang tetap memproses perintah grup
// walau mention tidak terdeteksi (mis. pengguna mengetik "@nama /azan" sebagai
// teks biasa). Akun lain tetap wajib di-mention agar tidak terjadi balasan ganda.
var groupFallbackAccount = strings.TrimSpace(os.Getenv("WA_GROUP_FALLBACK_ACCOUNT"))

// fallbackErrorText adalah balasan legacy bot ketika handler melempar error.
const fallbackErrorText = "Sorry, I am unable to process your request at the moment. Please try again later."

type CommandHandler struct {
	client     *whatsmeow.Client
	accountID  string
	subManager *subscriber.Manager
	rapidKeys  *rapidapi.KeyManager
	uploads    *uploadManager

	mu        sync.Mutex
	processed map[string]time.Time
	sent      map[string]time.Time

	// testSink dipakai unit test untuk menangkap balasan tanpa koneksi WhatsApp.
	testSink func(chat types.JID, text string)
}

func NewCommandHandler(client *whatsmeow.Client, subManager *subscriber.Manager, accountID string) *CommandHandler {
	return &CommandHandler{
		client:     client,
		accountID:  accountID,
		subManager: subManager,
		rapidKeys:  rapidapi.NewKeyManager(),
		uploads:    newUploadManager(client),
		processed:  make(map[string]time.Time),
		sent:       make(map[string]time.Time),
	}
}

// Identitas owner dibaca dari environment agar tidak hardcoded di kode
// (repo bisa dipublikasikan / dipakai ulang orang lain):
//
//	OWNER_NAME          nama lengkap, mis. untuk sapaan
//	OWNER_ALIASES       alias sapaan, pisahkan koma: "nama,nama lengkap"
//	OWNER_PORTFOLIO_URL URL portfolio yang ditampilkan di menu (opsional)
//	OWNER_GITHUB_URL    URL GitHub yang ditampilkan di menu (opsional)
//
// Dibaca saat dipanggil, bukan saat package init, karena .env baru
// dimuat di main() setelah init.
func ownerAliases() []string {
	seen := map[string]bool{}
	var aliases []string
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v != "" && !seen[v] {
			seen[v] = true
			aliases = append(aliases, v)
		}
	}
	add(os.Getenv("OWNER_NAME"))
	for _, a := range strings.Split(os.Getenv("OWNER_ALIASES"), ",") {
		add(a)
	}
	return aliases
}

// isOwnerGreeting mengenali sapaan ke owner, mis. "halo kak <alias>".
func isOwnerGreeting(lower string) bool {
	for _, alias := range ownerAliases() {
		for _, prefix := range []string{"halo kak ", "halo ", "hai kak ", "hai "} {
			if strings.Contains(lower, prefix+alias) {
				return true
			}
		}
	}
	return false
}

func ownerMenuLine() string {
	portfolio := strings.TrimSpace(os.Getenv("OWNER_PORTFOLIO_URL"))
	github := strings.TrimSpace(os.Getenv("OWNER_GITHUB_URL"))
	switch {
	case portfolio != "" && github != "":
		return fmt.Sprintf("Kunjungi web portfolio sederhana saya di: %s atau github saya %s\n", portfolio, github)
	case portfolio != "":
		return fmt.Sprintf("Kunjungi web portfolio sederhana saya di: %s\n", portfolio)
	case github != "":
		return fmt.Sprintf("Kunjungi github saya di: %s\n", github)
	default:
		return ""
	}
}

func (h *CommandHandler) GetBotMenu() string {
	return "\nList perintah:\n" +
		"1. ```/bot``` (masukkan pertanyaan yg ingin ditanyakan ke AI)\n" +
		"2. ```/draw``` (masukkan prompt gambar yg ingin dibuatkan oleh AI)\n" +
		"3. ```/azan <kota>``` (cek jadwal shalat & subscribe untuk mendapatkan notifikasi)\n" +
		"4. ```/short``` (masukkan URL yang ingin diperpendek)\n" +
		"5. ```/qr``` (buat QR code dari text atau URL)\n" +
		"6. ```/wiki``` (cari informasi di Wikipedia)\n" +
		"7. ```/pdf``` (kirim file gambar JPG/PNG untuk dikonversi ke PDF)\n" +
		"8. ```/jpg``` (kirim file PDF untuk dikonversi ke JPG)\n" +
		"9. ```/upload``` (upload gambar ke cloud storage dan dapatkan link/ URL - _kirim gambar dengan caption /upload atau ketik /upload untuk mode batch_)\n" +
		"10. Youtube/Instagram/Facebook/Linkedin video downloader. Langsung kirim linknya yg ingin didownload.\n" +
		"11. ...Fitur lainnya menyusul🚀\n\n" +
		ownerMenuLine() +
		"Terima kasih!"
}

// ---------------------------------------------------------------- message cache

func (h *CommandHandler) seenOnce(id string) bool {
	if id == "" {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for k, t := range h.processed {
		if now.Sub(t) > 30*time.Minute {
			delete(h.processed, k)
		}
	}
	if _, ok := h.processed[id]; ok {
		return false
	}
	h.processed[id] = now
	return true
}

func (h *CommandHandler) markSent(id string) {
	if id == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent[id] = time.Now()
}

func (h *CommandHandler) wasSent(id string) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.sent[id]
	return ok
}

// ---------------------------------------------------------------- entry point

// stripLeadingMentions membuang token mention di awal pesan, apa pun bentuknya:
// nomor (PN/LID, dengan atau tanpa sufiks device) maupun nama yang diketik
// manual seperti "@NamaOwner". Mention bernomor kadang memakai LID sementara
// daftar mentionedJID memakai PN, sehingga pencocokan per-JID bisa gagal dan
// perintah tidak pernah dikenali.
func stripLeadingMentions(body string) string {
	for {
		trimmed := strings.TrimSpace(body)
		if !strings.HasPrefix(trimmed, "@") {
			return trimmed
		}
		end := strings.IndexAny(trimmed, " 	\n\r")
		if end < 0 {
			return trimmed
		}
		token := trimmed[1:end]
		rest := strings.TrimSpace(trimmed[end:])
		if token == "" || len(token) > 64 {
			return trimmed
		}
		// Hanya buang token jika sisa pesan benar-benar berupa perintah atau
		// mention berikutnya, supaya "@nama halo" tidak ikut terpotong.
		if !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "!") && !strings.HasPrefix(rest, "@") {
			return trimmed
		}
		body = rest
	}
}

func (h *CommandHandler) HandleMessage(evt *events.Message) {
	if evt == nil || evt.Message == nil {
		return
	}
	info := evt.Info

	// Abaikan pesan dari newsletter dan status (parity: whatsappClient.js)
	if info.Chat.Server == types.NewsletterServer {
		return
	}
	if info.Chat.Server == types.BroadcastServer && info.Chat.User == "status" {
		return
	}

	// Jangan proses balasan yang dikirim bot sendiri
	if h.wasSent(string(info.ID)) {
		return
	}

	// Dedupe redelivery (parity: processedMessages)
	if !h.seenOnce(string(info.ID)) {
		return
	}

	body := extractText(evt.Message)

	// Di grup, bot hanya merespons jika di-mention. Pengecualian: satu akun
	// "fallback" (WA_GROUP_FALLBACK_ACCOUNT) tetap melayani perintah yang
	// ditulis dengan mention teks biasa seperti "@nama /azan", karena WhatsApp
	// tidak mengirim mentionedJID untuk teks yang diketik manual.
	if info.IsGroup {
		mentioned := mentionedJIDs(evt.Message)
		if debugGroup {
			log.Printf("[DBG-GROUP] chat=%s sender=%s mentioned=%v body=%q", info.Chat, info.Sender, mentioned, body)
		}

		trimmed := strings.TrimSpace(body)
		isCommand := strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "!")

		switch {
		case len(mentioned) > 0 && h.isBotMentioned(mentioned, body):
			body = stripLeadingMentions(stripMentions(body, mentioned))

		case len(mentioned) > 0:
			// Mention ada tetapi bukan akun ini: biarkan akun yang di-mention menjawab.
			if isCommand {
				log.Printf("ℹ️ Grup %s: perintah %q diabaikan karena mention bukan untuk akun ini (mention=%v, bot=%v)",
					info.Chat, body, mentioned, h.ownIdentifiers())
			}
			return

		case h.accountID != "" && h.accountID == groupFallbackAccount:
			stripped := stripLeadingMentions(body)
			if !strings.HasPrefix(stripped, "/") && !strings.HasPrefix(stripped, "!") {
				return
			}
			log.Printf("ℹ️ Grup %s: perintah %q diproses lewat akun fallback %s (mention tidak terdeteksi)",
				info.Chat, stripped, h.accountID)
			body = stripped

		default:
			if isCommand {
				log.Printf("ℹ️ Grup %s: perintah %q diabaikan karena bot tidak di-mention (bot=%v)",
					info.Chat, body, h.ownIdentifiers())
			}
			return
		}

		if debugGroup {
			log.Printf("[DBG-GROUP] body setelah strip mention=%q", body)
		}
	}

	body = strings.TrimSpace(body)

	defer func() {
		if r := recover(); r != nil {
			log.Printf("Handler panic on message %s: %v", info.ID, r)
			h.reply(evt, fallbackErrorText)
		}
	}()

	h.route(evt, body)
}

func mentionedJIDs(msg *waProto.Message) []string {
	if msg == nil {
		return nil
	}
	ctx := msg.GetExtendedTextMessage().GetContextInfo()
	if ctx == nil {
		ctx = msg.GetImageMessage().GetContextInfo()
	}
	if ctx == nil {
		ctx = msg.GetVideoMessage().GetContextInfo()
	}
	if ctx == nil {
		ctx = msg.GetDocumentMessage().GetContextInfo()
	}
	if ctx == nil {
		return nil
	}
	return ctx.GetMentionedJID()
}

func stripMentions(body string, mentioned []string) string {
	for _, jid := range mentioned {
		user := jid
		if i := strings.Index(user, "@"); i > 0 {
			user = user[:i]
		}
		body = strings.ReplaceAll(body, "@"+user, "")
	}
	return strings.TrimSpace(body)
}

func (h *CommandHandler) isBotMentioned(mentioned []string, body string) bool {
	ids := h.ownIdentifiers()
	if len(ids) == 0 {
		// Tidak bisa memastikan identitas bot: bersikap permisif (parity: fallback lama).
		return true
	}
	for _, m := range mentioned {
		user := m
		if i := strings.Index(user, "@"); i > 0 {
			user = user[:i]
		}
		for _, id := range ids {
			if user == id || strings.Contains(user, id) {
				return true
			}
		}
	}
	for _, id := range ids {
		if strings.Contains(body, "@"+id) {
			return true
		}
	}
	return false
}

// ownIdentifiers mengembalikan nomor PN dan LID milik bot (dukungan mention @lid).
func (h *CommandHandler) ownIdentifiers() []string {
	var out []string
	if h.client == nil || h.client.Store == nil {
		return out
	}
	if h.client.Store.ID != nil && h.client.Store.ID.User != "" {
		out = append(out, h.client.Store.ID.User)
	}
	if lid := h.client.Store.GetLID(); !lid.IsEmpty() && lid.User != "" {
		out = append(out, lid.User)
	}
	return out
}

// ---------------------------------------------------------------- router

func (h *CommandHandler) route(evt *events.Message, body string) {
	lower := strings.ToLower(body)
	chat := evt.Info.Chat
	hasMedia := messageHasMedia(evt.Message)

	// 1. Sesi upload (media / /done / /cancel)
	if h.uploads.isActive(chat.String()) && (hasMedia || lower == "/done" || lower == "/cancel") {
		h.handleImageKitUpload(evt, body)
		return
	}

	// 2. /upload
	if lower == "/upload" {
		h.handleImageKitUpload(evt, body)
		return
	}

	switch {
	// 3. Percakapan dasar & salam
	case body == "Hello":
		h.reply(evt, "Hello! How can I assist you today?\n"+h.GetBotMenu())
	case lower == "how are you?":
		h.reply(evt, "I am just a bot, but I am here to help you! \n"+h.GetBotMenu())
	case strings.Contains(lower, "assalamu'alaikum") || strings.Contains(lower, "assalamualaikum") || strings.Contains(body, "السلام عليكم"):
		h.reply(evt, "Wa'alaikumussalam! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"+h.GetBotMenu())
	case isOwnerGreeting(lower):
		h.reply(evt, "Halo! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"+h.GetBotMenu())

	// 4. /menu (+ alias Go)
	case lower == "/menu" || lower == "!menu" || lower == "/help" || lower == "!help":
		h.reply(evt, h.GetBotMenu())

	// 5. /short
	case strings.HasPrefix(lower, "/short"):
		h.reply(evt, h.handleShortlink(body))

	// 6. /qr
	case strings.HasPrefix(lower, "/qr"):
		h.handleQRCode(evt, body)

	// 7. /bot & /ai
	case strings.HasPrefix(lower, "/bot") || strings.HasPrefix(lower, "/ai"):
		h.handleHaiBot(evt, body)

	// 8. /draw
	case strings.HasPrefix(lower, "/draw"):
		h.handleDrawImage(evt, body)

	// 9. Facebook
	case facebookURLPattern.MatchString(body):
		h.handleFacebook(evt, body)

	// 10. /azan & /sholat
	case strings.HasPrefix(lower, "/azan") || strings.HasPrefix(lower, "!sholat") || strings.HasPrefix(lower, "/sholat"):
		h.handlePrayerTimes(evt, body)

	// 11. /wiki
	case strings.HasPrefix(lower, "/wiki "):
		h.reply(evt, h.handleWikipedia(body))

	// 12. Pixeldrain
	case pixeldrainPattern.MatchString(body):
		h.handlePixeldrain(evt, body)

	// 13. Twitter / X
	case twitterURLPattern.MatchString(body):
		h.handleTwitter(evt, body)

	// 14. YouTube
	case youtubePattern.MatchString(body):
		h.handleYouTubeDownload(evt, body)

	// 15. Instagram
	case instagramURLPattern.MatchString(body):
		h.reply(evt, h.handleInstagram(evt, body))

	// 16. /pdf & /jpg
	case strings.HasPrefix(lower, "/pdf") || strings.HasPrefix(lower, "/jpg"):
		h.handleDocumentConversion(evt, body)

	// 17. /subscribe & /subs
	case subscribePattern.MatchString(body):
		h.handleSubscribe(evt, body)

	// 18. /unsubscribe & /unsubs
	case unsubscribePattern.MatchString(body):
		h.handleUnsubscribe(evt, body)

	// 19. /ping (ekstensi Go)
	case lower == "!ping" || lower == "/ping":
		h.reply(evt, "pong! 🏓 (Go whatsmeow engine)")
	}
}

// ---------------------------------------------------------------- jadwal sholat

func (h *CommandHandler) handlePrayerTimes(evt *events.Message, body string) {
	lower := strings.ToLower(body)
	var city string
	switch {
	case strings.HasPrefix(lower, "/azan"):
		city = strings.TrimSpace(body[len("/azan"):])
	case strings.HasPrefix(lower, "!sholat"):
		city = strings.TrimSpace(body[len("!sholat"):])
	case strings.HasPrefix(lower, "/sholat"):
		city = strings.TrimSpace(body[len("/sholat"):])
	}

	if city == "" {
		h.reply(evt, "Format: /azan <nama_kota>\n\nContoh: /azan Jakarta\n\n"+h.GetBotMenu())
		return
	}

	if err := h.reply(evt, "⏳ Sedang mengambil data waktu shalat..."); err != nil {
		log.Printf("Failed to send loading reply: %v", err)
	}

	type result struct {
		sched *prayer.Schedule
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		sched, err := prayer.GetSchedule(city)
		ch <- result{sched, err}
	}()

	var sched *prayer.Schedule
	var err error
	timedOut := false
	select {
	case r := <-ch:
		sched, err = r.sched, r.err
	case <-time.After(15 * time.Second):
		timedOut = true
	}

	if timedOut {
		// Parity: Promise.race timeout di router legacy (memakai kata "shalat")
		h.reply(evt, "Maaf, terjadi kesalahan saat mengambil jadwal shalat. Silakan coba lagi nanti.")
		return
	}
	if err != nil {
		// Parity: catch di dalam handlers/prayerHandler.js (memakai kata "sholat")
		h.reply(evt, "Maaf, terjadi kesalahan saat mengambil jadwal sholat. Silakan coba lagi nanti.")
		return
	}
	if sched == nil {
		h.reply(evt, fmt.Sprintf("Maaf, kota *%s* tidak ditemukan. Silakan coba dengan nama kota yang lain.", city))
		return
	}

	now := time.Now()
	gregorianDate := formatIndonesianDate(now)

	isSubscribed := false
	for _, sub := range h.subManager.ListByPhone(evt.Info.Chat.String()) {
		if sub.Active && strings.EqualFold(sub.City, city) {
			isSubscribed = true
			break
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Jadwal Sholat di *%s*:\n", city)
	if sched.HijriDate != "" {
		fmt.Fprintf(&b, "_%s (%s)_\n\n", gregorianDate, sched.HijriDate)
	} else {
		fmt.Fprintf(&b, "_%s_\n\n", gregorianDate)
	}
	fmt.Fprintf(&b, "🌅 Subuh: %s\n", sched.Fajr)
	fmt.Fprintf(&b, "🌄 Terbit: %s\n", sched.Sunrise)
	fmt.Fprintf(&b, "☀️ Dzuhur: %s\n", sched.Dhuhr)
	fmt.Fprintf(&b, "🌤️ Ashar: %s\n", sched.Asr)
	fmt.Fprintf(&b, "🌆 Maghrib: %s\n", sched.Maghrib)
	fmt.Fprintf(&b, "🌙 Isya: %s\n\n", sched.Isha)
	b.WriteString("_Waktu sholat dapat bervariasi tergantung lokasi dan metode perhitungan._\n\n")

	if isSubscribed {
		fmt.Fprintf(&b, "✅ *Anda sudah berlangganan notifikasi shalat untuk kota/wilayah %s*\n\n", city)
		fmt.Fprintf(&b, "Ketik: /unsubscribe %s\n", city)
		fmt.Fprintf(&b, "Untuk berhenti berlangganan.\n\n%s", h.GetBotMenu())
	} else {
		fmt.Fprintf(&b, "⭕ *Anda belum berlangganan notifikasi shalat untuk kota/wilayah %s*\n\n", city)
		fmt.Fprintf(&b, "Ketik: /subscribe %s\n", city)
		fmt.Fprintf(&b, "Untuk mendapatkan notifikasi saat waktu shalat tiba.\n\n%s", h.GetBotMenu())
	}

	h.reply(evt, b.String())
}

func (h *CommandHandler) handleSubscribe(evt *events.Message, body string) {
	parts := strings.Fields(body)
	if len(parts) < 2 {
		h.reply(evt, "Format: /subscribe <nama_kota> atau /subs <nama_kota>\n\nContoh: /subscribe Jakarta atau /subs Jakarta")
		return
	}
	city := strings.TrimSpace(strings.Join(parts[1:], " "))
	ok, msg := h.subManager.Add(evt.Info.Chat.String(), city, h.accountID)
	if ok {
		h.reply(evt, fmt.Sprintf("✅ Terima kasih! Anda telah berlangganan notifikasi shalat untuk wilayah/kota *%s*.\n\nAnda akan menerima notifikasi otomatis setiap waktu shalat tiba.", city))
		return
	}
	h.reply(evt, "⚠️ "+msg)
}

func (h *CommandHandler) handleUnsubscribe(evt *events.Message, body string) {
	parts := strings.Fields(body)
	if len(parts) < 2 {
		h.reply(evt, "Format: /unsubscribe <nama_kota> atau /unsubs <nama_kota>\n\nContoh: /unsubscribe Jakarta atau /unsubs Jakarta")
		return
	}
	city := strings.TrimSpace(strings.Join(parts[1:], " "))
	ok, msg := h.subManager.Remove(evt.Info.Chat.String(), city)
	if ok {
		h.reply(evt, fmt.Sprintf("✅ Anda telah berhenti berlangganan notifikasi shalat untuk *%s*.", city))
		return
	}
	h.reply(evt, "⚠️ "+msg)
}

// ---------------------------------------------------------------- helpers

func (h *CommandHandler) reply(evt *events.Message, text string) error {
	return h.sendText(evt, text)
}

func messageHasMedia(msg *waProto.Message) bool {
	if msg == nil {
		return false
	}
	return msg.GetImageMessage() != nil || msg.GetVideoMessage() != nil ||
		msg.GetDocumentMessage() != nil || msg.GetAudioMessage() != nil ||
		msg.GetStickerMessage() != nil
}

func extractText(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if msg.Conversation != nil {
		return *msg.Conversation
	}
	if m := msg.GetExtendedTextMessage(); m.GetText() != "" {
		return m.GetText()
	}
	if m := msg.GetImageMessage(); m.GetCaption() != "" {
		return m.GetCaption()
	}
	if m := msg.GetVideoMessage(); m.GetCaption() != "" {
		return m.GetCaption()
	}
	if m := msg.GetDocumentMessage(); m.GetCaption() != "" {
		return m.GetCaption()
	}
	return ""
}

func formatIndonesianDate(t time.Time) string {
	days := []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	months := []string{
		"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}
	return fmt.Sprintf("%s, %d %s %d", days[t.Weekday()], t.Day(), months[t.Month()], t.Year())
}

// formatIndonesianDateShort meniru toLocaleDateString('id-ID', {day, month, year}).
func formatIndonesianDateShort(t time.Time) string {
	months := []string{
		"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()], t.Year())
}
