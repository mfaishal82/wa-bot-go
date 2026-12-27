# Deploy di Termux (Android)

Bot ini binary Go, jadi **pm2 tetap bisa dipakai** — cukup jalankan dengan
`interpreter: none` supaya pm2 tidak mencoba menjalankannya lewat Node.

## 1. Build di HP (wajib)

Binary harus dibuat untuk **aarch64**, bukan hasil build laptop (amd64).
`go-sqlite3` memakai cgo, jadi build langsung di Termux:

```bash
pkg install golang clang make tzdata
cd ~/wa.me-bot
git pull origin feat/rewrite-go-whatsmeow
go build -o bot .
```

Cek: `file bot` harus menampilkan `ELF 64-bit LSB ... ARM aarch64`.

## 2. Jalankan dengan pm2

```bash
cd ~/wa.me-bot
mkdir -p logs
pm2 delete wa-bot-go 2>/dev/null
pm2 start deploy/termux/ecosystem.config.js
pm2 save
pm2 logs wa-bot-go
```

Perintah harian:
```bash
pm2 status
pm2 restart wa-bot-go      # setelah rebuild binary
pm2 stop wa-bot-go
pm2 logs wa-bot-go --lines 100
```

Kalau tidak ingin memakai file ecosystem (setara):
```bash
pm2 start ./bot --name wa-bot-go --interpreter none --cwd ~/wa.me-bot \
    --restart-delay 5000 --max-restarts 20 --time
```

## 3. Auto-start setelah HP reboot

```bash
pkg install termux-boot
mkdir -p ~/.termux/boot
cp deploy/termux/boot.sh ~/.termux/boot/wa-bot.sh
chmod +x ~/.termux/boot/wa-bot.sh
```

`pm2 startup` tidak dipakai karena Termux tidak punya systemd — gunakan
`pm2 save` + script boot di atas.

## 4. Alternatif lebih ringan: termux-services (runit)

pm2 adalah aplikasi Node (~50 MB RAM) hanya untuk mengawasi binary Go ~30 MB.
Kalau ingin memangkas itu:

```bash
pkg install termux-services
mkdir -p ~/.termux/service/wa-bot
cp deploy/termux/runit-run ~/.termux/service/wa-bot/run
chmod +x ~/.termux/service/wa-bot/run
sv-enable wa-bot
sv up wa-bot
```

Perintah: `sv status wa-bot`, `sv restart wa-bot`, `sv down wa-bot`.
Service otomatis start saat Termux dibuka, dan log ada di
`~/wa.me-bot/logs` (tambahkan `log/run` bila ingin svlogd).

## 5. Android wajib dikonfigurasi

- Jalankan `termux-wake-lock` (sudah ada di script boot/runit).
- Setelan Android → Aplikasi → Termux → Baterai → **Unrestricted**.
- Biarkan notifikasi Termux tetap muncul (itu foreground service-nya).
- Tanpa ini, Android Doze akan membekukan proses dan notifikasi adzan terlewat
  (scheduler punya toleransi 15 menit, tapi HP yang tidur berjam-jam tetap
  kehilangan jadwal).

## 6. Pindah dari versi wwebjs

1. Hentikan bot lama supaya nomor yang sama tidak login dua kali:
   `pm2 stop <nama-app-lama>` (mis. `wa-bot`, `wa-bot 2`).
2. Login sesi baru (sesi Chromium tidak bisa dipakai ulang). Di Termux QR hanya
   tampil di layar HP yang sama, jadi lebih praktis pakai **kode pairing**:
   ```bash
   # .env
   WA_PAIR_PHONES="bot1:6281234567890,bot2:6289876543210"
   ```
   Jalankan bot, lalu di WhatsApp: Perangkat tertaut → Tautkan perangkat →
   Tautkan dengan nomor telepon → masukkan kode yang muncul di log
   (`pm2 logs wa-bot-go`). Tanpa variabel ini, bot menampilkan QR seperti biasa.
3. `data/prayerSubscribers.json` lama dipakai langsung; entri `@c.us` otomatis
   dinormalkan ke `@s.whatsapp.net`, jadi pelanggan lama tetap dapat notifikasi
   dan tetap bisa `/unsubscribe`.
4. Sesi baru tersimpan di `data/whatsapp_bot1.db` (SQLite), bukan folder
   `.wwebjs_auth`.
5. Set `WA_ACCOUNTS` dan `WA_NOTIFY_ACCOUNT` di `.env`, lalu:

```bash
curl -s localhost:4000/health
```

## 7. Update versi

```bash
cd ~/wa.me-bot
git pull origin feat/rewrite-go-whatsmeow
go build -o bot .
pm2 restart wa-bot-go     # atau: sv restart wa-bot
```