package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types/events"
)

const (
	ilovepdfMaxFileSize   = 15 * 1024 * 1024
	ilovepdfCompressAbove = 3 * 1024 * 1024
)

// ---------------------------------------------------------------- handler

func (h *CommandHandler) handleDocumentConversion(evt *events.Message, body string) {
	lower := strings.ToLower(body)

	var sourceFormat, targetFormat, tool string
	switch {
	case strings.HasPrefix(lower, "/pdf"):
		sourceFormat, targetFormat, tool = "image", "pdf", "imagepdf"
	case strings.HasPrefix(lower, "/jpg"):
		sourceFormat, targetFormat, tool = "pdf", "jpg", "pdfjpg"
	default:
		return
	}

	publicKey := strings.TrimSpace(os.Getenv("ILOVEPDF_PUBLIC_KEY"))
	secretKey := strings.TrimSpace(os.Getenv("ILOVEPDF_SECRET_KEY"))
	if publicKey == "" || secretKey == "" {
		h.reply(evt, "❌ API Key ILovePDF belum dikonfigurasi. Hubungi admin.")
		return
	}

	if !messageHasMedia(evt.Message) {
		h.reply(evt, fmt.Sprintf("❌ Silakan kirimkan file %s untuk dikonversi ke %s",
			strings.ToUpper(sourceFormat), strings.ToUpper(targetFormat)))
		return
	}

	data, mimetype, incomingName, ext, err := h.incomingMedia(evt)
	if err != nil || len(data) == 0 {
		h.reply(evt, "❌ Gagal mengunduh file")
		return
	}
	if ext == "" {
		ext = extFromMime(mimetype)
	}

	baseName := "document"
	if incomingName != "" {
		baseName = strings.TrimSuffix(filepath.Base(incomingName), filepath.Ext(incomingName))
	}

	if sourceFormat == "image" {
		switch ext {
		case "jpg", "jpeg", "png", "gif":
		default:
			h.reply(evt, fmt.Sprintf("❌ File harus berformat gambar (JPG/PNG/GIF). Anda mengirim .%s", orUnknown(ext)))
			return
		}
	} else if ext != "pdf" {
		h.reply(evt, fmt.Sprintf("❌ File harus berformat PDF. Anda mengirim .%s", orUnknown(ext)))
		return
	}

	inputName := fmt.Sprintf("temp_%d.%s", time.Now().UnixMilli(), ext)

	h.reply(evt, "⏳ Sedang mengkonversi file...")

	result, remaining, err := ilovepdfConvert(publicKey, secretKey, tool, data, inputName)
	if err != nil {
		log.Printf("iLovePDF conversion failed: %v", err)
		h.reply(evt, "❌ Gagal mengkonversi file: "+err.Error())
		return
	}

	outputName := fmt.Sprintf("%s.%s", baseName, targetFormat)

	if targetFormat == "jpg" && int64(len(result)) > ilovepdfCompressAbove {
		compressed, cerr := compressJPEG(result, ilovepdfMaxFileSize)
		if cerr != nil {
			log.Printf("JPEG compression error: %v", cerr)
			if int64(len(result)) > ilovepdfMaxFileSize {
				h.reply(evt, fmt.Sprintf("⚠️ File terlalu besar (%.2f MB) dan gagal dikompres. Maksimal 15MB.", mb(len(result))))
				return
			}
		} else {
			result = compressed
			if int64(len(result)) > ilovepdfMaxFileSize {
				h.reply(evt, fmt.Sprintf("⚠️ File terlalu besar setelah kompresi (%.2f MB). Maksimal 15MB. Silakan coba dengan file yang lebih kecil.", mb(len(result))))
				return
			}
		}
	}

	if int64(len(result)) > ilovepdfMaxFileSize {
		h.reply(evt, fmt.Sprintf("⚠️ File terlalu besar (%.2f MB). Maksimal 15MB untuk dikirim via WhatsApp.", mb(len(result))))
		return
	}

	mimeType := "application/octet-stream"
	if targetFormat == "pdf" {
		mimeType = "application/pdf"
	} else if targetFormat == "jpg" {
		mimeType = "image/jpeg"
	}

	caption := fmt.Sprintf("✅ File berhasil dikonversi!\n📄 %s\n%s → %s\nUkuran: %.2f MB\n\nSisa konversi: %s",
		outputName, strings.ToUpper(sourceFormat), strings.ToUpper(targetFormat), mb(len(result)), remaining)

	var sendErr error
	for attempt := 1; attempt <= 3; attempt++ {
		sendErr = h.sendDocument(evt, result, mimeType, outputName, caption)
		if sendErr == nil {
			return
		}
		log.Printf("Send attempt %d/3 failed: %v", attempt, sendErr)
		if attempt < 3 {
			time.Sleep(2 * time.Second)
		}
	}

	h.reply(evt, "❌ Gagal mengkonversi file: "+sendErr.Error())
}

func orUnknown(ext string) string {
	if ext == "" {
		return "unknown"
	}
	return ext
}

func mb(n int) float64 {
	return float64(n) / 1024 / 1024
}

// ---------------------------------------------------------------- iLovePDF

type ilovepdfStartResponse struct {
	Task           string `json:"task"`
	Server         string `json:"server"`
	RemainingFiles int    `json:"remaining_files"`
}

func ilovepdfConvert(publicKey, secretKey, tool string, data []byte, filename string) ([]byte, string, error) {
	token, err := ilovepdfAuth(publicKey)
	if err != nil {
		return nil, "", err
	}

	start, err := ilovepdfStart(token, tool)
	if err != nil {
		return nil, "", err
	}
	if start.Server == "" || start.Task == "" {
		return nil, "", fmt.Errorf("Task cannot be started")
	}

	server := start.Server
	if !strings.HasPrefix(server, "http") {
		server = "https://" + server
	}

	serverFilename, err := ilovepdfUpload(token, server, start.Task, data, filename)
	if err != nil {
		return nil, "", err
	}

	if err := ilovepdfProcess(token, server, start.Task, tool, serverFilename, filename); err != nil {
		return nil, "", err
	}

	result, err := ilovepdfDownload(token, server, start.Task)
	if err != nil {
		return nil, "", err
	}

	remaining := "N/A"
	if start.RemainingFiles > 0 {
		remaining = fmt.Sprintf("%d", start.RemainingFiles)
	}

	return result, remaining, nil
}

func ilovepdfAuth(publicKey string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"public_key": publicKey})

	req, err := http.NewRequest(http.MethodPost, "https://api.ilovepdf.com/v1/auth", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("auth gagal (HTTP %d)", resp.StatusCode)
	}

	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("Auth token cannot be retrieved")
	}
	return out.Token, nil
}

func ilovepdfStart(token, tool string) (*ilovepdfStartResponse, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.ilovepdf.com/v1/start/%s", tool), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("start gagal (HTTP %d)", resp.StatusCode)
	}

	var out ilovepdfStartResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func ilovepdfUpload(token, server, task string, data []byte, filename string) (string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("task", task)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, server+"/v1/upload", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("upload gagal (HTTP %d)", resp.StatusCode)
	}

	var out struct {
		ServerFilename string `json:"server_filename"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ServerFilename == "" {
		return "", fmt.Errorf("File cannot be uploaded")
	}
	return out.ServerFilename, nil
}

func ilovepdfProcess(token, server, task, tool, serverFilename, filename string) error {
	payload, _ := json.Marshal(map[string]interface{}{
		"task": task,
		"tool": tool,
		"files": []map[string]string{
			{"server_filename": serverFilename, "filename": filename},
		},
	})

	req, err := http.NewRequest(http.MethodPost, server+"/v1/process", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")

	resp, err := (&http.Client{Timeout: 180 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("proses gagal (HTTP %d)", resp.StatusCode)
	}

	var out struct {
		DownloadFilename string `json:"download_filename"`
		Status           string `json:"status"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return err
	}
	if out.Status != "" && strings.EqualFold(out.Status, "error") {
		return fmt.Errorf("Task cannot be processed")
	}
	return nil
}

func ilovepdfDownload(token, server, task string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/v1/download/%s", server, task), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{Timeout: 180 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download gagal (HTTP %d)", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("File cannot be downloaded")
	}
	return data, nil
}

// compressJPEG menurunkan kualitas JPEG bertahap sampai di bawah maxSize.
func compressJPEG(data []byte, maxSize int64) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	quality := 80
	for {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, err
		}
		out := buf.Bytes()
		if int64(len(out)) <= maxSize || quality <= 20 {
			return out, nil
		}
		quality -= 10
	}
}
