# Routes Documentation

Dokumentasi lengkap untuk semua API endpoints yang tersedia di WA Bot.

## Health Check Routes

### GET /
Status check bot
```json
{
  "message": "WA bot running normally 🏃‍♂️",
  "timestamp": "2025-11-02T06:00:00.000Z",
  "status": "online"
}
```

### GET /health
Detailed health check
```json
{
  "status": "healthy",
  "uptime": 3600.5,
  "timestamp": "2025-11-02T06:00:00.000Z",
  "memory": { ... },
  "version": "v18.0.0"
}
```

---

## Message Routes

### POST /send-message
Kirim pesan ke nomor tertentu

**Request Body:**
```json
{
  "number": "628123456789",
  "message": "Halo, ini pesan dari bot!"
}
```

**Response:**
```json
{
  "success": true,
  "messageId": "true_628123456789@c.us_ABC123",
  "timestamp": 1667546400
}
```

**Error Response:**
```json
{
  "error": "Nomor dan pesan wajib diisi"
}
```

### GET /get-groups
Dapatkan daftar semua grup

**Response:**
```json
[
  {
    "id": "120123456789-1234567890@g.us",
    "name": "Nama Grup 1",
    "participants": 15
  },
  {
    "id": "120987654321-9876543210@g.us",
    "name": "Nama Grup 2",
    "participants": 8
  }
]
```

**Error Response:**
```json
{
  "error": "Client belum siap"
}
```

---

## Prayer Routes

### GET /test-prayer-notification
Test notifikasi shalat (GET method)

**Query Parameters:**
- `prayer` (optional): Nama shalat yang ingin ditest
  - Valid values: `Fajr`, `Dhuhr`, `Asr`, `Maghrib`, `Isha`
  - Default: `Dhuhr`

**Examples:**
```
GET /test-prayer-notification
GET /test-prayer-notification?prayer=Fajr
GET /test-prayer-notification?prayer=Maghrib
```

**Response:**
```json
{
  "success": true,
  "message": "Test notifikasi Dhuhr telah dikirim",
  "prayer": "Dhuhr"
}
```

**Error Response (Invalid Prayer):**
```json
{
  "error": "Prayer name tidak valid",
  "validPrayers": ["Fajr", "Dhuhr", "Asr", "Maghrib", "Isha"],
  "usage": "GET /test-prayer-notification?prayer=Dhuhr"
}
```

### POST /test-prayer-notification
Test notifikasi shalat (POST method)

**Request Body:**
```json
{
  "prayerName": "Fajr"
}
```

**Response:**
```json
{
  "success": true,
  "message": "Test notifikasi Fajr telah dikirim",
  "prayer": "Fajr"
}
```

---

## Automatic Prayer Notifications

Bot akan otomatis mengirim notifikasi shalat setiap hari ke subscriber yang sudah terdaftar.

### Subscribe ke notifikasi shalat
Kirim pesan ke bot:
```
/subscribe [nama_kota]

Contoh:
/subscribe Jakarta
/subscribe Depok
/subscribe Bandung
```

### Unsubscribe dari notifikasi shalat
Kirim pesan ke bot:
```
/unsubscribe [nama_kota]

Contoh:
/unsubscribe Jakarta
```

---

## Error Handling

Semua endpoint dapat mengembalikan error dengan status code:

| Status Code | Meaning |
|-------------|---------|
| 400 | Bad Request - Parameter tidak valid |
| 500 | Internal Server Error - Error di server |
| 503 | Service Unavailable - Client belum siap |

---

## Testing dengan cURL

```bash
# Health check
curl http://localhost:4000/

# Get groups
curl http://localhost:4000/get-groups

# Send message
curl -X POST http://localhost:4000/send-message \
  -H "Content-Type: application/json" \
  -d '{"number":"628123456789","message":"Halo!"}'

# Test prayer notification
curl "http://localhost:4000/test-prayer-notification?prayer=Dhuhr"

# Test prayer notification (POST)
curl -X POST http://localhost:4000/test-prayer-notification \
  -H "Content-Type: application/json" \
  -d '{"prayerName":"Fajr"}'
```

---

## Testing dengan Postman

1. **Import Collection:**
   - Buat request baru di Postman
   - Set method ke GET/POST
   - Masukkan URL endpoint

2. **Example Endpoints:**
   - Health: `{{base_url}}/`
   - Get Groups: `{{base_url}}/get-groups`
   - Send Message: `{{base_url}}/send-message`
   - Prayer Test: `{{base_url}}/test-prayer-notification?prayer=Dhuhr`

---

## Status & Response Codes

### Success (2xx)
- `200 OK`: Request berhasil
- `201 Created`: Resource berhasil dibuat

### Client Error (4xx)
- `400 Bad Request`: Parameter tidak valid atau tidak lengkap
- `503 Service Unavailable`: WhatsApp client belum siap

### Server Error (5xx)
- `500 Internal Server Error`: Terjadi error di server

---

## Notes

- Bot harus sudah di-scan dengan QR code sebelum dapat menerima/mengirim pesan
- Prayer notifications memerlukan subscriber yang terdaftar di `data/prayerSubscribers.json`
- Semua nomor telepon harus dalam format Indonesia (628xxxxx)
- Group ID format: `{number}-{timestamp}@g.us`
- Personal ID format: `{number}@c.us`
