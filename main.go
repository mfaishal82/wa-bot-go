package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"wa.me-bot/pkg/handler"
	"wa.me-bot/pkg/rapidapi"
	"wa.me-bot/pkg/scheduler"
	"wa.me-bot/pkg/subscriber"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type AccountInstance struct {
	ID         string
	Client     *whatsmeow.Client
	CmdHandler *handler.CommandHandler
}

type BotServer struct {
	accounts    map[string]*AccountInstance
	subManager  *subscriber.Manager
	prayerSched *scheduler.PrayerScheduler
	startTime   time.Time
}

// pairPhoneFor membaca WA_PAIR_PHONES ("bot1:628xxx,bot2:628yyy") untuk login
// tanpa scan QR — penting di Termux karena QR hanya tampil di terminal HP itu sendiri.
func pairPhoneFor(accID string) string {
	raw := strings.TrimSpace(os.Getenv("WA_PAIR_PHONES"))
	if raw == "" {
		return ""
	}
	for _, pair := range strings.Split(raw, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), ":", 2)
		if len(parts) != 2 {
			continue
		}
		if strings.TrimSpace(parts[0]) == accID {
			return strings.TrimSpace(parts[1])
		}
	}
	return ""
}

func getAccountIDs() []string {
	raw := os.Getenv("WA_ACCOUNTS")
	if raw == "" {
		return []string{"bot1", "bot2"}
	}
	parts := strings.Split(raw, ",")
	var list []string
	for _, p := range parts {
		clean := strings.TrimSpace(p)
		if clean != "" {
			list = append(list, clean)
		}
	}
	if len(list) == 0 {
		return []string{"bot1", "bot2"}
	}
	return list
}

// loadDotEnv membaca .env tanpa menimpa environment yang sudah di-set
// (parity: require('dotenv').config() pada versi Node).
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])
		value = strings.Trim(value, `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, value)
	}
}

// connectWithPairing menangani login pertama sebuah akun. Kode pairing hanya
// berlaku ~160 detik, jadi bila kedaluwarsa percobaan diulang otomatis dan kode
// baru dicetak kembali — pengguna bisa kapan saja mengetik kode terakhir.
func connectWithPairing(ctx context.Context, client *whatsmeow.Client, accID string) {
	phone := pairPhoneFor(accID)

	for attempt := 1; client.Store.ID == nil; attempt++ {
		qrChan, _ := client.GetQRChannel(ctx)
		if err := client.Connect(); err != nil {
			log.Printf("[%s] Gagal menghubungkan client (percobaan %d): %v", accID, attempt, err)
			time.Sleep(5 * time.Second)
			continue
		}

		fmt.Printf("\n==========================================\n")
		if phone != "" {
			fmt.Printf("[%s] Login kode pairing (%s) — percobaan %d:\n", accID, phone, attempt)
		} else {
			fmt.Printf("[%s] Scan QR code ini untuk login:\n", accID)
		}
		fmt.Printf("==========================================\n")

		pairRequested := false
		for evt := range qrChan {
			if evt.Event != "code" {
				fmt.Printf("[%s] Login event: %s\n", accID, evt.Event)
				continue
			}

			// PairPhone wajib dipanggil setelah event QR pertama (koneksi siap).
			if phone != "" && !pairRequested {
				pairRequested = true
				code, err := client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
				if err != nil {
					fmt.Printf("[%s] Gagal membuat kode pairing: %v (pakai QR di bawah)\n", accID, err)
				} else {
					fmt.Printf("\n>>> KODE PAIRING [%s]: %s   (berlaku ~2 menit)\n", accID, code)
					fmt.Printf("    WhatsApp > Perangkat tertaut > Tautkan perangkat\n")
					fmt.Printf("    > Tautkan dengan nomor telepon > masukkan kode di atas\n\n")
				}
			}

			// Saat memakai kode pairing, blok QR tidak dicetak supaya log tidak
			// membanjiri layar dan kode mudah dibaca.
			if phone == "" {
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
			}
		}

		if client.Store.ID == nil {
			fmt.Printf("[%s] Kode kedaluwarsa/belum dipakai. Membuat kode baru...\n", accID)
			client.Disconnect()
			time.Sleep(3 * time.Second)
		}
	}

	fmt.Printf("✅ [%s] WhatsApp Connected as: %s\n", accID, client.Store.ID.String())
}

func main() {
	loadDotEnv(".env")
	dbLog := waLog.Stdout("Database", "WARN", true)
	ctx := context.Background()

	os.MkdirAll("data", 0755)

	accountIDs := getAccountIDs()
	fmt.Printf("🚀 Memulai Multi-Account WhatsApp (Total: %d akun: %s)\n", len(accountIDs), strings.Join(accountIDs, ", "))

	subManager := subscriber.NewManager("data/prayerSubscribers.json")
	accounts := make(map[string]*AccountInstance)

	for _, accID := range accountIDs {
		dbPath := fmt.Sprintf("file:data/whatsapp_%s.db?_foreign_keys=on", accID)
		container, err := sqlstore.New(ctx, "sqlite3", dbPath, dbLog)
		if err != nil {
			log.Fatalf("[%s] Gagal inisialisasi SQLite database store: %v", accID, err)
		}

		deviceStore, err := container.GetFirstDevice(ctx)
		if err != nil {
			log.Fatalf("[%s] Gagal mendapatkan device store: %v", accID, err)
		}

		clientLog := waLog.Stdout("Client-"+accID, "INFO", true)
		client := whatsmeow.NewClient(deviceStore, clientLog)
		cmdHandler := handler.NewCommandHandler(client, subManager, accID)

		instance := &AccountInstance{
			ID:         accID,
			Client:     client,
			CmdHandler: cmdHandler,
		}

		// Register handler pesan masuk untuk setiap akun
		client.AddEventHandler(func(evt interface{}) {
			switch v := evt.(type) {
			case *events.Message:
				instance.CmdHandler.HandleMessage(v)
			}
		})

		// Hubungkan akun
		if client.Store.ID != nil {
			if err := client.Connect(); err != nil {
				log.Printf("[%s] Gagal menghubungkan: %v", accID, err)
			} else {
				fmt.Printf("✅ [%s] WhatsApp Connected as: %s\n", accID, client.Store.ID.String())
			}
		} else {
			connectWithPairing(ctx, client, accID)
		}

		accounts[accID] = instance
	}

	server := &BotServer{
		accounts:   accounts,
		subManager: subManager,
		startTime:  time.Now(),
	}

	// Jalankan scheduler adzan di background.
	// Pengiriman memakai akun pemilik subscriber (accountId) dan otomatis
	// mencoba akun lain jika akun tersebut bukan anggota chat/grup tujuan.
	accIDs := make([]string, 0, len(accounts))
	clients := make(map[string]*whatsmeow.Client, len(accounts))
	for id, inst := range accounts {
		accIDs = append(accIDs, id)
		clients[id] = inst.Client
	}
	sort.Strings(accIDs)

	notifyAccount := strings.TrimSpace(os.Getenv("WA_NOTIFY_ACCOUNT"))
	if notifyAccount != "" {
		if _, ok := accounts[notifyAccount]; !ok {
			fmt.Printf("⚠️  WA_NOTIFY_ACCOUNT=%s tidak ditemukan, memakai akun pertama (%s)\n", notifyAccount, accIDs[0])
		} else {
			// WA_NOTIFY_ACCOUNT hanya menjadi preferensi urutan fallback;
			// akun pemilik subscriber tetap dicoba lebih dulu.
			reordered := []string{notifyAccount}
			for _, id := range accIDs {
				if id != notifyAccount {
					reordered = append(reordered, id)
				}
			}
			accIDs = reordered
		}
	}

	var prayerSched *scheduler.PrayerScheduler
	if len(accIDs) > 0 {
		prayerSched = scheduler.NewPrayerScheduler(clients, accIDs, subManager)
		prayerSched.Start()
	}
	server.prayerSched = prayerSched

	// Jalankan HTTP REST API server
	go server.startHTTPServer()

	// Graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nMematikan seluruh akun bot secara aman...")
	for id, inst := range accounts {
		inst.Client.Disconnect()
		fmt.Printf("Akun %s terputus.\n", id)
	}
	fmt.Println("Semua bot berhasil dimatikan.")
}

// anyClient mengembalikan client terhubung pertama (urut ID akun agar deterministik).
func (s *BotServer) anyClient() *whatsmeow.Client {
	ids := make([]string, 0, len(s.accounts))
	for id := range s.accounts {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		if c := s.accounts[id].Client; c != nil && c.IsConnected() {
			return c
		}
	}
	if len(ids) > 0 {
		return s.accounts[ids[0]].Client
	}
	return nil
}

func (s *BotServer) startHTTPServer() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "4000"
	}
	// Default bind localhost saja: akses dari luar lewat Cloudflare Tunnel
	// (yang forward ke localhost), bukan langsung dari jaringan lokal.
	bind := os.Getenv("WA_API_BIND")
	if bind == "" {
		bind = "127.0.0.1"
	}
	mux := http.NewServeMux()

	// GET / - parity dengan routes/healthRoutes.js
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":   "WA bot running normally 🏃‍♂️",
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"status":    "online",
		})
	})

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		accStatus := make(map[string]bool)
		for id, inst := range s.accounts {
			accStatus[id] = inst.Client.IsConnected()
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "healthy",
			"uptime":    time.Since(s.startTime).Seconds(),
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"engine":    "whatsmeow (Golang Multi-Account)",
			"accounts":  accStatus,
		})
	})

	mux.HandleFunc("/send-message", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Account string `json:"account"`
			To      string `json:"to"`
			Number  string `json:"number"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		// Tentukan akun pengirim
		var senderClient *whatsmeow.Client
		if req.Account != "" {
			if inst, ok := s.accounts[req.Account]; ok {
				senderClient = inst.Client
			}
		}
		if senderClient == nil {
			for _, inst := range s.accounts {
				senderClient = inst.Client
				break
			}
		}

		if senderClient == nil || !senderClient.IsConnected() {
			http.Error(w, "Tidak ada akun WhatsApp yang terhubung", http.StatusServiceUnavailable)
			return
		}

		destination := req.To
		if destination == "" {
			destination = req.Number
		}
		if destination == "" || req.Message == "" {
			http.Error(w, "Nomor dan pesan wajib diisi", http.StatusBadRequest)
			return
		}

		cleanTo := strings.ReplaceAll(strings.ReplaceAll(destination, "+", ""), " ", "")
		if !strings.Contains(cleanTo, "@") {
			// Parity: nomor lokal 08xx dipetakan ke 628xx
			if strings.HasPrefix(cleanTo, "0") {
				cleanTo = "62" + cleanTo[1:]
			}
			cleanTo = cleanTo + "@s.whatsapp.net"
		}

		targetJID, err := types.ParseJID(cleanTo)
		if err != nil {
			http.Error(w, fmt.Sprintf("Invalid JID: %v", err), http.StatusBadRequest)
			return
		}

		msg := &waProto.Message{Conversation: proto.String(req.Message)}
		resp, err := senderClient.SendMessage(context.Background(), targetJID, msg)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to send: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":   true,
			"messageId": string(resp.ID),
			"timestamp": resp.Timestamp.Unix(),
			"to":        targetJID.String(),
			"message":   req.Message,
		})
	})

	// GET /get-groups - parity dengan routes/messageRoutes.js
	// ?accountId=bot1 memilih akun tertentu; tanpa itu dipakai akun terhubung pertama.
	mux.HandleFunc("/get-groups", func(w http.ResponseWriter, r *http.Request) {
		sender := s.anyClient()
		if wanted := strings.TrimSpace(r.URL.Query().Get("accountId")); wanted != "" {
			if inst, ok := s.accounts[wanted]; ok {
				sender = inst.Client
			} else {
				http.Error(w, "Akun tidak dikenal: "+wanted, http.StatusBadRequest)
				return
			}
		}
		if sender == nil || !sender.IsConnected() {
			http.Error(w, "Client belum siap", http.StatusServiceUnavailable)
			return
		}

		groups, err := sender.GetJoinedGroups(context.Background())
		if err != nil {
			http.Error(w, "Gagal mengambil daftar grup", http.StatusInternalServerError)
			return
		}

		list := make([]map[string]interface{}, 0, len(groups))
		for _, g := range groups {
			list = append(list, map[string]interface{}{
				"id":           g.JID.String(),
				"name":         g.Name,
				"participants": len(g.Participants),
			})
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	})

	// GET|POST /test-prayer-notification - parity dengan routes/prayerRoutes.js
	mux.HandleFunc("/test-prayer-notification", func(w http.ResponseWriter, r *http.Request) {
		valid := []string{"Fajr", "Dhuhr", "Asr", "Maghrib", "Isha"}

		prayerName := ""
		switch r.Method {
		case http.MethodGet:
			prayerName = r.URL.Query().Get("prayer")
		case http.MethodPost:
			var req struct {
				PrayerName string `json:"prayerName"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			prayerName = req.PrayerName
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if prayerName == "" {
			prayerName = "Dhuhr"
		}
		validPrayer := false
		for _, v := range valid {
			if v == prayerName {
				validPrayer = true
				break
			}
		}
		if !validPrayer {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"error":        "Prayer name tidak valid",
				"validPrayers": valid,
			})
			return
		}

		if s.prayerSched == nil {
			http.Error(w, "Client belum siap", http.StatusServiceUnavailable)
			return
		}
		if err := s.prayerSched.RunNow(prayerName); err != nil {
			http.Error(w, "Gagal mengirim test notifikasi", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": fmt.Sprintf("Test notifikasi %s sedang dikirim...", prayerName),
			"prayer":  prayerName,
		})
	})

	// GET /api-keys/status - hanya nama variabel, bukan nilai key
	mux.HandleFunc("/api-keys/status", func(w http.ResponseWriter, r *http.Request) {
		names := rapidapi.NewKeyManager().Names()
		keys := make([]map[string]interface{}, 0, len(names))
		for i, n := range names {
			keys = append(keys, map[string]interface{}{"name": n, "index": i})
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":   true,
			"keys":      keys,
			"totalKeys": len(keys),
			"note":      "Rotation is stateless - always starts from first key on each request",
		})
	})

	if os.Getenv("WA_API_KEY") == "" {
		log.Printf("⚠️ WA_API_KEY belum di-set: HTTP API menolak semua request (503) sampai key dikonfigurasi")
	}
	server := &http.Server{
		Addr:              bind + ":" + port,
		Handler:           newIPRateLimiter(60, time.Minute).middleware(apiKeyAuth(mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("🚀 HTTP Server listening on %s:%s (API key auth)\n", bind, port)
	if err := server.ListenAndServe(); err != nil {
		log.Printf("HTTP Server error: %v", err)
	}
}
