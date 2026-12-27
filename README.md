# wa-bot-go

## Pengenalan
Proyek ini adalah bot WhatsApp sederhana yang menggunakan `wwebjs.dev` untuk merespons pesan yang diterima. Bot dapat dengan mudah diinisialisasi dan dapat merespons pesan menggunakan berbagai layanan seperti AI, downloader video, dan lainnya.

## 🚀 Deployment Options

### 🐳 Docker (Recommended untuk Server)
Untuk deployment di server/VPS menggunakan Docker:

**Quick Start:**
```bash
# Setup environment
cp .env.example .env
# Edit .env dengan API keys Anda

# Start dengan helper script
./docker.sh start
./docker.sh logs  # Lihat QR code
```

📖 **Dokumentasi lengkap:**
- [QUICKSTART-DOCKER.md](QUICKSTART-DOCKER.md) - Panduan cepat 5 menit
- [README-DOCKER.md](README-DOCKER.md) - Dokumentasi lengkap Docker

### 💻 Local Development
Untuk development di local machine:

## Prasyarat
- Node.js 18+
- NPM atau Yarn
- Akun WhatsApp

## Instalasi
1. Clone repository ini:
    ```bash
    git clone https://github.com/mfaishal82/wa-bot-go
    cd wa-bot-go
    ```

2. Install dependensi:
    ```bash
    npm install
    ```
    atau
    ```bash
    yarn install
    ```

3. Setup environment variables:
    ```bash
    cp .env.example .env
    ```
    
    Edit file `.env` dan isi dengan API keys Anda. Dapatkan API key dari:
    - **Gemini AI**: https://makersuite.google.com/app/apikey
    - **RapidAPI**: https://rapidapi.com/
    - **ImageKit**: https://imagekit.io/dashboard (optional)
    
    RapidAPI endpoints yang digunakan:
    - https://rapidapi.com/nguyenmanhict-MuTUtGWD7K/api/social-download-all-in-one
    - https://rapidapi.com/safesite15/api/instagram-downloader-download-instagram-stories-videos4
    - https://rapidapi.com/vikas5914/api/facebook-reel-and-video-downloader

## Menjalankan Bot
Untuk menjalankan bot, gunakan perintah berikut:
    ```
    npm run dev
    ```
    atau
    ```
    nodemon app
    ```
Tunggu sampai QR code muncul. Pindai QR code dengan akun WhatsApp Anda. Setelah muncul pesan "Client is ready" di terminal, bot siap digunakan.

## Fitur & Perintah
Bot mendukung perintah-perintah berikut:

| Command | Description | Example |
|---------|-------------|---------|
| `/menu` | Tampilkan menu bantuan | `/menu` |
| `/bot [pertanyaan]` | Tanya AI (Gemini) | `/bot Apa itu kecerdasan buatan?` |
| `/ai [pertanyaan]` | Alias untuk `/bot` | `/ai Jelaskan Docker` |
| `/draw [deskripsi]` | Generate gambar dari teks | `/draw Sunset at beach` |
| `/azan [kota]` | Jadwal waktu shalat | `/azan Jakarta` |
| `/subscribe [kota]` | Langganan notifikasi shalat | `/subscribe Bandung` |
| `/unsubscribe [kota]` | Berhenti langganan | `/unsubscribe Bandung` |
| `/short [url]` | Perpendek URL | `/short https://example.com/...` |
| `/qr [text]` | Generate QR code | `/qr Hello World` |
| `/wiki [query]` | Cari di Wikipedia | `/wiki Albert Einstein` |
| `/upload` | Upload gambar ke ImageKit | `/upload` (lalu kirim gambar) |
| Kirim link | Auto-download media | YouTube, Instagram, Facebook, Twitter/X |

Cukup kirim link media sosial dan bot akan mengunduhnya untuk Anda.

## Contoh Penggunaan
- `/bot Apa itu kecerdasan buatan?`
- `/draw Seekor kucing mengenakan kacamata hitam`
- `/azan Jakarta`
- `/short https://www.example.com/url/yang/sangat/panjang`
- `/qr Halo Dunia`
- `/wiki Albert Einstein`
- Kirim link YouTube/Instagram/Facebook untuk mengunduh video

## Kontribusi
Kontribusi sangat diterima! Silakan buat pull request atau buka issue untuk saran dan perbaikan.

## 📡 API Endpoints

Bot juga menyediakan REST API:

- `GET /health` - Health check
- `GET /accounts` - Daftar akun WhatsApp yang terkonfigurasi beserta status siapnya
- `POST /send-message` - Kirim pesan programmatically
- `GET /get-groups` - Dapatkan daftar grup WhatsApp

Contoh:
```bash
curl -X POST http://localhost:4000/send-message \
  -H "Content-Type: application/json" \
  -d '{"number": "628123456789", "message": "Hello!"}'
```

### Multi-Akun WhatsApp

Secara default bot hanya login dengan satu akun. Untuk menjalankan beberapa akun sekaligus
(masing-masing dengan sesi login dan instance Chromium sendiri), set env var `WA_ACCOUNTS`
dengan daftar id akun dipisahkan koma, misalnya:

```
WA_ACCOUNTS=sales,support
```

Saat start, tiap akun akan menampilkan QR code sendiri di terminal (diberi label `[sales]`,
`[support]`, dst) untuk di-scan. Endpoint `/send-message`, `/get-groups`, dan
`/test-prayer-notification` menerima parameter `account` (di body untuk POST, di query
string untuk GET) untuk memilih akun mana yang dipakai; jika dikosongkan, akun pertama yang
terdaftar di `WA_ACCOUNTS` dipakai sebagai default.

> Catatan: mengaktifkan `WA_ACCOUNTS` (termasuk membiarkannya kosong sehingga memakai id
> `default`) mengganti lokasi penyimpanan sesi login, sehingga QR code perlu di-scan ulang
> sekali setelah upgrade dari versi single-akun sebelumnya.

## 🔔 Fitur Notifikasi Shalat Otomatis

Bot dapat mengirim notifikasi otomatis setiap waktu shalat tiba:

1. User subscribe: `/subscribe Jakarta`
2. Bot akan otomatis kirim notifikasi setiap adzan
3. Berhenti: `/unsubscribe Jakarta`

Notifikasi menggunakan jadwal dari API Aladhan dengan penyesuaian waktu sesuai Kemenag RI.

## 📂 Struktur Proyek

```
wa-bot-go/
├── handlers/          # Message handlers untuk setiap fitur
├── services/          # Background services (cron jobs)
├── routes/            # Express API routes
├── utils/             # Helper functions
├── config/            # Configuration files
├── app.js             # Main application
├── whatsappClient.js  # WhatsApp client setup
└── docker/            # Docker configuration files
```

## 🐛 Troubleshooting

### QR Code tidak muncul
- Pastikan puppeteer terinstall dengan benar
- Hapus folder `.wwebjs_auth` dan restart

### Session hilang setelah restart
- Backup folder `.wwebjs_auth` secara berkala
- Gunakan Docker dengan volume mounting untuk persistent storage

### Bot tidak merespon
- Check logs untuk error
- Pastikan semua API keys valid
- Pastikan nomor tidak di-block WhatsApp

## 🤝 Kontribusi
Kontribusi sangat diterima! Silakan buat pull request atau buka issue untuk saran dan perbaikan.

## 📄 Lisensi
Proyek ini berlisensi di bawah MIT License.

## 📚 Dokumentasi Tambahan

- [QUICKSTART-DOCKER.md](QUICKSTART-DOCKER.md) - Quick start dengan Docker
- [README-DOCKER.md](README-DOCKER.md) - Dokumentasi lengkap Docker deployment
- `.env.example` - Template environment variables

---

**Made with ❤️ by Muhammad Faisal**

🌐 Portfolio: https://mfaishal.my.id/  
💻 GitHub: https://github.com/mfaishal82

Terima kasih! 🚀