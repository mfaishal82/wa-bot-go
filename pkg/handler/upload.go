package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const uploadSessionTimeout = 5 * time.Minute

type uploadedFile struct {
	Name string
	Size int64
	URL  string
}

type uploadSession struct {
	mu    sync.Mutex
	files []uploadedFile
	timer *time.Timer
	chat  types.JID
}

type uploadManager struct {
	client   *whatsmeow.Client
	mu       sync.Mutex
	sessions map[string]*uploadSession
}

func newUploadManager(client *whatsmeow.Client) *uploadManager {
	return &uploadManager{client: client, sessions: make(map[string]*uploadSession)}
}

func (m *uploadManager) isActive(chat string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.sessions[chat]
	return ok
}

func (m *uploadManager) get(chat string) *uploadSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[chat]
}

func (m *uploadManager) start(chat string, jid types.JID) *uploadSession {
	m.mu.Lock()
	defer m.mu.Unlock()

	s := &uploadSession{chat: jid}
	s.timer = time.AfterFunc(uploadSessionTimeout, func() {
		m.sendSummary(chat, true)
	})
	m.sessions[chat] = s
	return s
}

func (m *uploadManager) finish(chat string) *uploadSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[chat]
	if !ok {
		return nil
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	delete(m.sessions, chat)
	return s
}

func (m *uploadManager) sendSummary(chat string, isTimeout bool) {
	s := m.finish(chat)
	if s == nil {
		return
	}

	phone := strings.Split(chat, "@")[0]

	var b strings.Builder
	if isTimeout {
		b.WriteString("⏱️ *Upload Session Timeout*\n\n")
	} else {
		b.WriteString("📊 *Upload Session Selesai*\n\n")
	}

	s.mu.Lock()
	files := append([]uploadedFile(nil), s.files...)
	s.mu.Unlock()

	if len(files) == 0 {
		b.WriteString("Tidak ada gambar yang diupload.")
	} else {
		fmt.Fprintf(&b, "✅ Total: %d gambar berhasil diupload\n\n", len(files))
		fmt.Fprintf(&b, "📁 Folder: %s\n\n", phone)
		b.WriteString("🔗 *Link Gambar:*\n")
		for i, f := range files {
			fmt.Fprintf(&b, "\n%d. %s\n", i+1, f.Name)
			fmt.Fprintf(&b, "   📊 %s\n", formatFileSize(f.Size))
			fmt.Fprintf(&b, "   %s\n", f.URL)
		}
	}

	if m.client == nil {
		return
	}
	if _, err := m.client.SendMessage(context.Background(), s.chat, &waProto.Message{Conversation: proto.String(b.String())}); err != nil {
		fmt.Printf("[Upload] Error sending summary: %v\n", err)
	}
}

// ---------------------------------------------------------------- handler

func (h *CommandHandler) handleImageKitUpload(evt *events.Message, body string) {
	chat := evt.Info.Chat.String()
	phone := strings.Split(chat, "@")[0]
	folder := "/" + phone
	hasMedia := messageHasMedia(evt.Message)
	lower := strings.ToLower(strings.TrimSpace(body))

	// Skenario 1: /upload tanpa gambar -> mulai sesi batch
	if lower == "/upload" && !hasMedia {
		if h.uploads.isActive(chat) {
			h.reply(evt, "⚠️ Kamu sudah dalam mode upload. Kirim gambar atau ketik /done untuk selesai.")
			return
		}
		h.uploads.start(chat, evt.Info.Chat)
		h.reply(evt, "📤 *Mode Upload Aktif!*\n\n"+
			"✅ Kirim gambar sebanyak yang kamu mau\n"+
			"✅ Ketik /done untuk selesai\n"+
			"✅ Ketik /cancel untuk batalkan\n\n"+
			"⏱️ Session akan otomatis berakhir dalam 5 menit jika tidak ada aktivitas.")
		return
	}

	// Skenario 2: gambar dengan caption /upload -> quick upload
	if hasMedia && lower == "/upload" {
		h.reply(evt, "⏳ Mengupload gambar...")

		data, mimetype, _, _, err := h.incomingMedia(evt)
		if err != nil {
			h.reply(evt, "❌ Terjadi kesalahan saat upload. Coba lagi nanti.")
			return
		}
		if !strings.Contains(mimetype, "image") {
			h.reply(evt, "❌ File harus berupa gambar (jpg, png, gif, dll)")
			return
		}

		ext := imageExt(mimetype)
		fileName := fmt.Sprintf("img_%d.%s", time.Now().UnixMilli(), ext)

		res, err := uploadToImageKit(data, fileName, folder)
		if err != nil {
			h.reply(evt, "❌ Upload gagal: "+err.Error())
			return
		}

		h.reply(evt, "✅ *Gambar berhasil diupload!*\n\n"+
			fmt.Sprintf("📁 Nama: %s\n", res.Name)+
			fmt.Sprintf("📊 Ukuran: %s\n", formatFileSize(res.Size))+
			fmt.Sprintf("🔗 Link:\n%s", res.URL))
		return
	}

	// Skenario 3: dalam sesi dan mengirim gambar
	session := h.uploads.get(chat)
	if session != nil && hasMedia {
		data, mimetype, _, _, err := h.incomingMedia(evt)
		if err != nil {
			h.reply(evt, "❌ Terjadi kesalahan saat upload gambar ini.")
			return
		}
		if !strings.Contains(mimetype, "image") {
			h.reply(evt, "⚠️ Hanya gambar yang bisa diupload. File diabaikan.")
			return
		}

		ext := imageExt(mimetype)
		fileName := fmt.Sprintf("img_%d.%s", time.Now().UnixMilli(), ext)

		res, err := uploadToImageKit(data, fileName, folder)
		if err != nil {
			h.reply(evt, "❌ Upload gagal: "+err.Error())
			return
		}

		session.mu.Lock()
		session.files = append(session.files, *res)
		count := len(session.files)
		session.mu.Unlock()

		h.reply(evt, fmt.Sprintf("✅ Gambar %d berhasil diupload!", count))
		return
	}

	// Skenario 4: /done
	if lower == "/done" {
		if session == nil {
			h.reply(evt, "⚠️ Kamu tidak sedang dalam mode upload.")
			return
		}
		h.uploads.sendSummary(chat, false)
		return
	}

	// Skenario 5: /cancel
	if lower == "/cancel" {
		if session == nil {
			h.reply(evt, "⚠️ Kamu tidak sedang dalam mode upload.")
			return
		}
		h.uploads.finish(chat)
		h.reply(evt, "❌ Mode upload dibatalkan.")
	}
}

// ---------------------------------------------------------------- ImageKit

func imageKitConfig() (privateKey, urlEndpoint string) {
	return strings.TrimSpace(os.Getenv("IMAGEKIT_PRIVATE_KEY")), strings.TrimSpace(os.Getenv("IMAGEKIT_URL_ENDPOINT"))
}

func formatFileSize(bytes int64) string {
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.2f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%.2f MB", float64(bytes)/(1024*1024))
	}
}

func uploadToImageKit(data []byte, fileName, folder string) (*uploadedFile, error) {
	privateKey, _ := imageKitConfig()
	if privateKey == "" {
		return nil, fmt.Errorf("ImageKit belum dikonfigurasi di .env")
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	_ = writer.WriteField("file", base64.StdEncoding.EncodeToString(data))
	_ = writer.WriteField("fileName", fileName)
	_ = writer.WriteField("folder", folder)
	_ = writer.WriteField("useUniqueFileName", "true")
	_ = writer.WriteField("tags", "whatsapp-bot,user-upload")

	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, "https://upload.imagekit.io/api/v1/files/upload", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(privateKey+":")))

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var out struct {
		URL  string `json:"url"`
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.URL == "" {
		return nil, fmt.Errorf("respon ImageKit tidak valid")
	}

	return &uploadedFile{Name: out.Name, Size: out.Size, URL: out.URL}, nil
}

// ensure whatsmeow import tetap dipakai jika client nil-safe di masa depan
var _ = whatsmeow.MediaImage
