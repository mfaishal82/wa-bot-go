package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"wa.me-bot/pkg/rapidapi"

	"go.mau.fi/whatsmeow/types/events"
)

const (
	aiRateLimitText = "Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti."
)

// systemPromptAmadeus identik dengan handlers/ai-bot.js pada branch main.
func systemPromptAmadeus() string {
	return fmt.Sprintf("Anda adalah Amadeus, asisten AI Whatsapp yang selalu menjawab dalam bahasa Indonesia. "+
		"Berikan jawaban yang sopan, informatif, dan mudah dipahami. "+
		"Untuk waktu atau tanggal hari ini (jika diperlukan) adalah %s", formatIndonesianDateShort(time.Now()))
}

func (h *CommandHandler) handleHaiBot(evt *events.Message, body string) {
	lower := strings.ToLower(body)
	var prompt string
	if strings.HasPrefix(lower, "/bot") {
		prompt = strings.TrimSpace(body[len("/bot"):])
	} else {
		prompt = strings.TrimSpace(body[len("/ai"):])
	}

	if prompt == "" {
		h.reply(evt, "Tanyakan sesuatu setelah command /bot, contoh:\n/bot jelaskan apa itu golang")
		return
	}

	h.reply(evt, "Tunggu sebentar, pesan anda sedang diproses oleh AI...")

	res, err := h.askAI(prompt)
	if err != nil {
		h.reply(evt, aiErrorMessage(err))
		return
	}
	h.reply(evt, res)
}

func aiErrorMessage(err error) string {
	if errors.Is(err, rapidapi.ErrAllKeysExhausted) {
		return aiRateLimitText
	}
	return "Terjadi kesalahan saat mencoba mendapatkan respon. Silakan coba lagi nanti."
}

func (h *CommandHandler) askAI(prompt string) (string, error) {
	system := systemPromptAmadeus()

	reqData := map[string]interface{}{
		"max_tokens": 256,
		"messages": []map[string]string{
			{"content": system, "role": "system"},
			{"content": prompt, "role": "user"},
		},
		"system_prompt": system,
		"temperature":   0.9,
		"top_k":         5,
		"top_p":         0.9,
		"web_access":    false,
	}

	bodyBytes, _ := json.Marshal(reqData)
	headers := map[string]string{
		"x-rapidapi-host": "chatgpt-42.p.rapidapi.com",
		"Content-Type":    "application/json",
	}

	resp, err := h.rapidKeys.DoRequestWithRotation("POST", "https://chatgpt-42.p.rapidapi.com/conversationgpt4-2", headers, bodyBytes)
	if err != nil {
		log.Printf("AI request failed: %v", err)
		return "", err
	}

	var res struct {
		Status bool   `json:"status"`
		Result string `json:"result"`
	}
	if err := json.Unmarshal(resp, &res); err != nil {
		return "Maaf, terjadi kesalahan saat memproses permintaan Anda.", nil
	}
	if res.Status && res.Result != "" {
		return res.Result, nil
	}
	return "Maaf, terjadi kesalahan saat memproses permintaan Anda.", nil
}

func (h *CommandHandler) handleDrawImage(evt *events.Message, body string) {
	prompt := strings.TrimSpace(body[len("/draw"):])
	if prompt == "" {
		h.reply(evt, "Masukkan prompt gambar setelah command /draw.\n\nContoh:\n/draw kucing lucu memakai topi")
		return
	}

	if err := h.reply(evt, "Tunggu sebentar, gambar sedang dibuat..."); err != nil {
		log.Printf("Failed to send loading reply: %v", err)
	}

	reqData := map[string]interface{}{
		"text":   prompt,
		"width":  512,
		"height": 512,
		"steps":  1,
	}
	bodyBytes, _ := json.Marshal(reqData)
	headers := map[string]string{
		"x-rapidapi-host": "chatgpt-42.p.rapidapi.com",
		"Content-Type":    "application/json",
	}

	resp, err := h.rapidKeys.DoRequestWithRotation("POST", "https://chatgpt-42.p.rapidapi.com/texttoimage3", headers, bodyBytes)
	if err != nil {
		if errors.Is(err, rapidapi.ErrAllKeysExhausted) {
			h.reply(evt, "❌ Semua API key sudah mencapai batas. Silakan coba lagi nanti.")
			return
		}
		log.Printf("Draw request failed: %v", err)
		h.reply(evt, "❌ Terjadi kesalahan saat mencoba membuat gambar. Silakan coba lagi nanti.")
		return
	}

	var res struct {
		GeneratedImage string `json:"generated_image"`
	}
	if err := json.Unmarshal(resp, &res); err != nil || res.GeneratedImage == "" {
		h.reply(evt, "❌ Maaf, terjadi kesalahan saat membuat gambar.")
		return
	}

	caption := fmt.Sprintf("✅ Gambar berhasil dibuat!\n📝 Prompt: %s", prompt)

	imageData, err := downloadURL(res.GeneratedImage)
	if err != nil {
		h.reply(evt, fmt.Sprintf("%s\n\n🔗 Link: %s", caption, res.GeneratedImage))
		return
	}

	if err := h.sendImage(evt, imageData, "image/png", caption, "generated_image.png"); err != nil {
		log.Printf("Failed to send generated image: %v", err)
		h.reply(evt, fmt.Sprintf("%s\n\n🔗 Link: %s", caption, res.GeneratedImage))
	}
}
