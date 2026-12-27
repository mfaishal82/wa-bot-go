# wa.me-bot (Go / Whatsmeow Edition)

Migrasi bot WhatsApp dari **Node.js (`whatsapp-web.js` + Headless Chromium)** ke **Golang (`whatsmeow`)**.

Paritas perilaku mengacu pada branch `main` (versi wwebjs): perintah, teks balasan, dan
perilaku non-perintah (filter newsletter/status, dedupe pesan, mention grup, sesi upload,
scheduler adzan) dibuat sama.

---

## ⚡ Keunggulan vs Versi Node.js
1. **RAM jauh lebih rendah:** ~20–40 MB (sebelumnya 600 MB–1 GB karena Chromium).
2. **Stabil jangka panjang:** tanpa kebocoran memori browser / OOM di Termux & VPS.
3. **Sesi di SQLite:** `data/whatsapp_<akun>.db`, tidak butuh folder cache Chromium.
4. **Booting instan** (hitungan milidetik).

---

## 🚀 Cara Menjalankan

### 1. Prasyarat
Go 1.24+ (diuji dengan Go 1.27):
```bash
# Termux
pkg install golang

# Ubuntu/Debian
sudo apt install golang-go
```

### 2. Konfigurasi
```bash
cp .env.example .env
# isi rapid_api_key, ImageKit, iLovePDF, dsb.
```
`.env` dibaca otomatis saat start (tanpa menimpa environment yang sudah di-set).
Nama key RapidAPI menerima huruf kecil (`rapid_api_key`) maupun huruf besar (`RAPIDAPI_KEY`).

### 3. Build & jalankan
```bash
go build -o bot .
./bot
```
Scan QR yang muncul di terminal. Sesi tersimpan di `data/whatsapp_<akun>.db`.

### 4. Test
```bash
go test ./...
```

---

## 📱 Perintah (paritas dengan `main`)

| Perintah | Keterangan |
| :--- | :--- |
| `Hello`, `how are you?`, `assalamualaikum…`, `halo kak <nama owner>…` | Sapaan + menu |
| `/menu` (juga `!menu`, `/help`, `!help`) | Daftar perintah |
| `/bot <prompt>` / `/ai <prompt>` | Amadeus AI (chatgpt-42) |
| `/draw <prompt>` | Gambar AI 512×512 |
| `/azan <kota>` (juga `/sholat`, `!sholat`) | Jadwal sholat + status langganan |
| `/subscribe <kota>` / `/subs <kota>` | Berlangganan notifikasi adzan |
| `/unsubscribe <kota>` / `/unsubs <kota>` | Berhenti berlangganan |
| `/qr <text/url>` | QR code sebagai gambar |
| `/short <url>` | Perpendek URL (TinyURL) |
| `/wiki <topik>` | Wikipedia ID → fallback EN |
| `/upload` + gambar, `/done`, `/cancel` | Upload gambar ke ImageKit (mode batch 5 menit) |
| `/pdf` + gambar | Gambar → PDF (iLovePDF) |
| `/jpg` + PDF | PDF → JPG (iLovePDF, kompres < 15 MB) |
| Link YouTube / Instagram / Facebook / Twitter-X / Pixeldrain | Downloader / metadata |
| `/ping` | Cek engine |

Catatan: `/draw` tanpa prompt membalas panduan singkat (lebih ramah daripada versi lama
yang mengirim permintaan kosong). Alias `!menu`, `/help`, `/sholat`, `!subs`, `!unsubs`
adalah tambahan Go yang tidak mengubah perilaku perintah utama.

---

## 🕌 Scheduler Notifikasi Adzan

* Ticker tiap menit, zona `Asia/Jakarta`.
* Format pesan identik dengan `services/prayerNotificationService.js`
  (mis. `🌅 Waktu shalat *Subuh* telah tiba\n\nKota: X\nWaktu: 04:32 WIB`).
* Toleransi 15 menit (catch-up) seperti versi Node.
* Penanda "sudah dikirim" **persisten** di `data/prayerSubscribers.json`
  (`sentNotifications`, retensi 7 hari) sehingga restart tidak mengirim dobel.
* Cache jadwal harian per kota (`cache`) untuk menghemat kuota API.
* Data subscriber lama dari versi wwebjs (`…@c.us`) otomatis dinormalkan ke
  `…@s.whatsapp.net`, jadi langganan lama tetap bisa dipakai dan di-unsubscribe.
* Akun pengirim ditentukan `WA_NOTIFY_ACCOUNT` (default: id akun urut pertama).

---

## 🌐 REST API (port 4000)

| Endpoint | Keterangan |
| :--- | :--- |
| `GET /` | Health ringkas (`WA bot running normally 🏃‍♂️`) |
| `GET /health` | `status: healthy`, uptime, engine, status tiap akun |
| `POST /send-message` | Body `{number|to, message, account?}`; nomor `08…` otomatis jadi `628…` |
| `GET /get-groups` | Daftar grup yang diikuti |
| `GET|POST /test-prayer-notification` | Kirim notifikasi uji (`prayer`/`prayerName`) |
| `GET /api-keys/status` | Nama variabel key RapidAPI (bukan nilainya) |

---

## 🗂️ Struktur

```
main.go                    # bootstrap multi-akun, REST API, load .env
pkg/handler/               # router + semua perintah (handler, media, ai, downloader,
                           # tools, document, upload)
pkg/prayer/                # Aladhan (method 99 + methodSettings + offset) → MyQuran
pkg/scheduler/             # notifikasi adzan
pkg/subscriber/            # penyimpanan langganan, dedupe, cache
pkg/rapidapi/              # rotasi API key + error berstatus
```