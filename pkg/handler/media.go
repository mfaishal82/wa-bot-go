package handler

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

// sendText mengirim teks dengan quote ke pesan asal (parity: message.reply()).
func (h *CommandHandler) sendText(evt *events.Message, text string) error {
	if evt == nil {
		return fmt.Errorf("no message")
	}
	target := evt.Info.Chat

	if h.testSink != nil {
		h.testSink(target, text)
		return nil
	}
	if h.client == nil {
		return fmt.Errorf("client not ready")
	}

	resp, err := h.client.SendMessage(context.Background(), target, newTextMessage(evt, text))
	if err != nil {
		// Fallback tanpa quote: sebagian chat (mis. pesan dari perangkat lain) menolak quote.
		resp, err = h.client.SendMessage(context.Background(), target, &waProto.Message{
			Conversation: proto.String(text),
		})
		if err != nil {
			return err
		}
	}
	h.markSent(string(resp.ID))
	return nil
}

// sendImage mengirim gambar dengan caption.
func (h *CommandHandler) sendImage(evt *events.Message, data []byte, mimetype, caption, filename string) error {
	if h.client == nil || evt == nil {
		return fmt.Errorf("client not ready")
	}
	if mimetype == "" {
		mimetype = "image/jpeg"
	}

	uploaded, err := h.client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}

	img := &waProto.ImageMessage{
		Caption:       proto.String(caption),
		Mimetype:      proto.String(mimetype),
		URL:           &uploaded.URL,
		DirectPath:    &uploaded.DirectPath,
		MediaKey:      uploaded.MediaKey,
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uint64(len(data))),
	}
	if cfg, _, derr := image.DecodeConfig(bytes.NewReader(data)); derr == nil {
		img.Width = proto.Uint32(uint32(cfg.Width))
		img.Height = proto.Uint32(uint32(cfg.Height))
	}
	if evt.Message != nil && evt.Info.ID != "" {
		img.ContextInfo = quoteContext(evt)
	}

	resp, err := h.client.SendMessage(context.Background(), evt.Info.Chat, &waProto.Message{ImageMessage: img})
	if err != nil {
		return err
	}
	h.markSent(string(resp.ID))
	return nil
}

// sendDocument mengirim dokumen (PDF/JPG hasil konversi).
func (h *CommandHandler) sendDocument(evt *events.Message, data []byte, mimetype, filename, caption string) error {
	if h.client == nil || evt == nil {
		return fmt.Errorf("client not ready")
	}
	if mimetype == "" {
		mimetype = "application/octet-stream"
	}

	uploaded, err := h.client.Upload(context.Background(), data, whatsmeow.MediaDocument)
	if err != nil {
		return err
	}

	doc := &waProto.DocumentMessage{
		Caption:       proto.String(caption),
		FileName:      proto.String(filename),
		Title:         proto.String(filename),
		Mimetype:      proto.String(mimetype),
		URL:           &uploaded.URL,
		DirectPath:    &uploaded.DirectPath,
		MediaKey:      uploaded.MediaKey,
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uint64(len(data))),
	}
	if evt.Message != nil && evt.Info.ID != "" {
		doc.ContextInfo = quoteContext(evt)
	}

	resp, err := h.client.SendMessage(context.Background(), evt.Info.Chat, &waProto.Message{DocumentMessage: doc})
	if err != nil {
		return err
	}
	h.markSent(string(resp.ID))
	return nil
}

func quoteContext(evt *events.Message) *waProto.ContextInfo {
	return &waProto.ContextInfo{
		StanzaID:      proto.String(string(evt.Info.ID)),
		Participant:   proto.String(evt.Info.Sender.String()),
		QuotedMessage: evt.Message,
	}
}

func newTextMessage(evt *events.Message, text string) *waProto.Message {
	if evt != nil && evt.Message != nil && evt.Info.ID != "" {
		return &waProto.Message{
			ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: quoteContext(evt),
			},
		}
	}
	return &waProto.Message{Conversation: proto.String(text)}
}

// httpNewRequest membuat request JSON.
func httpNewRequest(method, targetURL string, payload []byte) (*http.Request, error) {
	req, err := http.NewRequest(method, targetURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// downloadURL mengambil konten dari sebuah URL.
func downloadURL(targetURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; wa-bot/1.0)")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// incomingMedia mengunduh media dari pesan masuk.
func (h *CommandHandler) incomingMedia(evt *events.Message) (data []byte, mimetype, filename, ext string, err error) {
	if h.client == nil || evt == nil || evt.Message == nil {
		return nil, "", "", "", fmt.Errorf("no media")
	}

	if img := evt.Message.GetImageMessage(); img != nil {
		data, err = h.client.Download(context.Background(), img)
		if err != nil {
			return nil, "", "", "", err
		}
		return data, img.GetMimetype(), "", extFromMime(img.GetMimetype()), nil
	}

	if doc := evt.Message.GetDocumentMessage(); doc != nil {
		data, err = h.client.Download(context.Background(), doc)
		if err != nil {
			return nil, "", "", "", err
		}
		name := doc.GetFileName()
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		if ext == "" {
			ext = extFromMime(doc.GetMimetype())
		}
		return data, doc.GetMimetype(), name, ext, nil
	}

	return nil, "", "", "", fmt.Errorf("unsupported media type")
}

func imageExt(mimetype string) string {
	ext := strings.TrimPrefix(strings.ToLower(mimetype), "image/")
	ext = strings.TrimPrefix(ext, "x-")
	ext = strings.ReplaceAll(ext, "jpeg", "jpg")
	if ext == "" {
		ext = "jpg"
	}
	return ext
}

func extFromMime(mimetype string) string {
	m := strings.ToLower(mimetype)
	switch {
	case strings.Contains(m, "jpeg"), strings.Contains(m, "jpg"):
		return "jpg"
	case strings.Contains(m, "png"):
		return "png"
	case strings.Contains(m, "gif"):
		return "gif"
	case strings.Contains(m, "pdf"):
		return "pdf"
	case strings.Contains(m, "webp"):
		return "webp"
	}
	return ""
}

func logSendError(what string, err error) {
	if err != nil {
		log.Printf("Failed to send %s: %v", what, err)
	}
}
