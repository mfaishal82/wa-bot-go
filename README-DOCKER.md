# 🐳 Docker Deployment Guide - wa.me-bot

Panduan lengkap untuk menjalankan WhatsApp Bot menggunakan Docker.

## 📋 Prerequisites

- Docker Engine 20.10+ ([Install Docker](https://docs.docker.com/get-docker/))
- Docker Compose 2.0+ (biasanya sudah termasuk dalam Docker Desktop)
- File `.env` dengan API keys yang valid

## 🚀 Quick Start

### 1. Setup Environment Variables

Copy file `.env.example` menjadi `.env` dan isi dengan API keys Anda:

```bash
cp .env.example .env
```

Edit file `.env` dan isi dengan kredensial Anda:

```env
GEMINI_API_KEY=your_actual_gemini_api_key
RAPIDAPI_KEY=your_actual_rapidapi_key
IMAGEKIT_PUBLIC_KEY=your_imagekit_public_key
IMAGEKIT_PRIVATE_KEY=your_imagekit_private_key
IMAGEKIT_URL_ENDPOINT=https://ik.imagekit.io/your_id
```

### 2. Build & Run dengan Docker Compose (Recommended)

```bash
# Build dan jalankan container
docker-compose up -d

# Lihat logs untuk scan QR code
docker-compose logs -f whatsapp-bot
```

### 3. Scan QR Code

Setelah container berjalan, QR code akan muncul di logs. Scan dengan WhatsApp Anda:

```bash
docker-compose logs -f whatsapp-bot
```

Tunggu sampai muncul pesan: **"🤖WhatsApp Bot client is ready!"**

### 4. Stop Container

```bash
docker-compose down
```

## 🔧 Manual Docker Commands

Jika tidak menggunakan Docker Compose:

### Build Image

```bash
docker build -t wa-me-bot .
```

### Run Container

```bash
docker run -d \
  --name wa-me-bot \
  -p 4000:4000 \
  --env-file .env \
  -v $(pwd)/data/.wwebjs_auth:/app/.wwebjs_auth \
  -v $(pwd)/data/.wwebjs_cache:/app/.wwebjs_cache \
  -v $(pwd)/logs:/app/logs \
  -v $(pwd)/data:/app/data \
  -v $(pwd)/temp:/app/temp \
  --restart unless-stopped \
  wa-me-bot
```

### View Logs

```bash
docker logs -f wa-me-bot
```

### Stop & Remove Container

```bash
docker stop wa-me-bot
docker rm wa-me-bot
```

## 📂 Volume Mounting

Container menggunakan volume untuk menyimpan data persistent:

| Volume Path | Purpose | Description |
|------------|---------|-------------|
| `.wwebjs_auth/` | Session WhatsApp | Menyimpan autentikasi WhatsApp agar tidak perlu scan QR setiap restart |
| `.wwebjs_cache/` | Cache WhatsApp Web | Cache untuk mempercepat loading |
| `logs/` | Application logs | Log aplikasi |
| `data/` | Data storage | Data subscription, dll |
| `temp/` | Temporary files | File temporary untuk download |

**⚠️ PENTING:** Jangan hapus folder `data/.wwebjs_auth/` jika tidak ingin scan QR code ulang!

## 🔍 Monitoring & Management

### Check Container Status

```bash
docker-compose ps
```

### View Real-time Logs

```bash
docker-compose logs -f
```

### Restart Container

```bash
docker-compose restart
```

### Update & Rebuild

```bash
# Pull latest code (jika dari git)
git pull

# Rebuild dan restart
docker-compose up -d --build
```

### Access Container Shell

```bash
docker-compose exec whatsapp-bot sh
```

### Check Container Health

```bash
docker inspect wa-me-bot --format='{{.State.Health.Status}}'
```

## 🌐 API Endpoints

Setelah container berjalan, API tersedia di:

- **Health Check:** `http://localhost:4000/health`
- **Send Message:** `POST http://localhost:4000/send-message`
- **Get Groups:** `GET http://localhost:4000/get-groups`

Test health check:

```bash
curl http://localhost:4000/health
```

## 🐛 Troubleshooting

### Container tidak bisa start

```bash
# Check logs
docker-compose logs whatsapp-bot

# Check permission di folder volume
sudo chown -R $USER:$USER ./data ./logs ./temp
```

### QR Code tidak muncul

```bash
# Pastikan logs terlihat
docker-compose logs -f whatsapp-bot

# Atau restart container
docker-compose restart
```

### Session WhatsApp hilang

```bash
# Backup folder auth dulu (jika ada)
cp -r data/.wwebjs_auth data/.wwebjs_auth.backup

# Hapus dan scan ulang
rm -rf data/.wwebjs_auth/*
docker-compose restart
```

### Out of Memory Error

Edit `docker-compose.yml` dan tingkatkan memory limit:

```yaml
deploy:
  resources:
    limits:
      memory: 3G  # Tingkatkan dari 2G ke 3G
```

### Puppeteer/Chrome Error

```bash
# Rebuild image dengan pull base image terbaru
docker-compose build --no-cache
docker-compose up -d
```

## 📊 Resource Requirements

**Minimum:**
- CPU: 1 core
- RAM: 512MB
- Disk: 2GB

**Recommended:**
- CPU: 2 cores
- RAM: 2GB
- Disk: 5GB

## 🔐 Security Best Practices

1. **Jangan commit file `.env`** ke git
2. **Gunakan secrets management** untuk production (Docker Secrets, Kubernetes Secrets)
3. **Update base image secara berkala:**
   ```bash
   docker-compose pull
   docker-compose up -d --build
   ```
4. **Batasi akses port** hanya untuk IP yang diperlukan
5. **Backup folder `.wwebjs_auth/`** secara berkala

## 🚢 Production Deployment

### Deploy ke VPS/Server

1. **Install Docker di server:**
   ```bash
   curl -fsSL https://get.docker.com -o get-docker.sh
   sudo sh get-docker.sh
   ```

2. **Clone repository:**
   ```bash
   git clone https://github.com/mfaishal82/wa-bot-go.git
   cd wa.me-bot
   ```

3. **Setup .env dan jalankan:**
   ```bash
   cp .env.example .env
   nano .env  # Edit dengan kredensial Anda
   docker-compose up -d
   ```

4. **Setup reverse proxy (optional - Nginx):**
   ```nginx
   server {
       listen 80;
       server_name bot.yourdomain.com;
       
       location / {
           proxy_pass http://localhost:4000;
           proxy_http_version 1.1;
           proxy_set_header Upgrade $http_upgrade;
           proxy_set_header Connection 'upgrade';
           proxy_set_header Host $host;
           proxy_cache_bypass $http_upgrade;
       }
   }
   ```

### Auto-restart dengan systemd (Alternative)

Create file `/etc/systemd/system/wa-bot.service`:

```ini
[Unit]
Description=WhatsApp Bot Docker Container
Requires=docker.service
After=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=/path/to/wa.me-bot
ExecStart=/usr/bin/docker-compose up -d
ExecStop=/usr/bin/docker-compose down
TimeoutStartSec=0

[Install]
WantedBy=multi-user.target
```

Enable dan start:

```bash
sudo systemctl enable wa-bot
sudo systemctl start wa-bot
```

## 📝 Backup & Restore

### Backup

```bash
# Backup semua data penting
tar -czf wa-bot-backup-$(date +%Y%m%d).tar.gz \
  data/.wwebjs_auth \
  data/ \
  .env

# Atau backup hanya session
tar -czf wa-bot-session-$(date +%Y%m%d).tar.gz data/.wwebjs_auth
```

### Restore

```bash
# Extract backup
tar -xzf wa-bot-backup-20240101.tar.gz

# Restart container
docker-compose restart
```

## 📚 Additional Resources

- [Docker Documentation](https://docs.docker.com/)
- [Docker Compose Documentation](https://docs.docker.com/compose/)
- [whatsapp-web.js Documentation](https://wwebjs.dev/)
- [Project Repository](https://github.com/mfaishal82/wa-bot-go)

## 🆘 Support

Jika mengalami masalah:

1. Check logs: `docker-compose logs -f`
2. Check main README: `README.md`
3. Open issue di GitHub: [Issues](https://github.com/mfaishal82/wa-bot-go/issues)

---

**Happy Deploying! 🚀**

Portfolio: https://mfaishal.my.id/ | GitHub: https://github.com/mfaishal82