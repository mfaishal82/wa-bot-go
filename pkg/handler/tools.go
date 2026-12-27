package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types/events"
)

// ---------------------------------------------------------------- /qr

func (h *CommandHandler) handleQRCode(evt *events.Message, body string) {
	text := strings.TrimSpace(body[len("/qr"):])
	if text == "" {
		h.reply(evt, "❌ Silakan masukkan text atau URL setelah command /qr\n\nContoh:\n/qr https://example.com\n/qr Halo Dunia")
		return
	}

	if err := h.reply(evt, "⏳ QR code sedang dibuat..."); err != nil {
		log.Printf("Failed to send loading reply: %v", err)
	}

	qrImageURL := fmt.Sprintf("https://api.qrserver.com/v1/create-qr-code/?size=500x500&data=%s", url.QueryEscape(text))
	caption := fmt.Sprintf("🔲 QR Code Generated\n\n📝 Text: %s", text)

	imageData, err := downloadURL(qrImageURL)
	if err != nil {
		log.Printf("QR image download failed: %v", err)
		h.reply(evt, fmt.Sprintf("🔲 QR Code dapat diakses di:\n%s\n\n💡 Atau copy URL di atas ke browser untuk download", qrImageURL))
		return
	}

	if err := h.sendImage(evt, imageData, "image/png", caption, fmt.Sprintf("QRCode_%d.png", time.Now().Unix())); err != nil {
		log.Printf("QR image send failed: %v", err)
		h.reply(evt, fmt.Sprintf("🔲 QR Code dapat diakses di:\n%s\n\n💡 Atau copy URL di atas ke browser untuk download", qrImageURL))
	}
}

// ---------------------------------------------------------------- /short

func (h *CommandHandler) handleShortlink(body string) string {
	targetURL := strings.TrimSpace(body[len("/short"):])
	if targetURL == "" {
		return "Silakan masukkan URL yang ingin diperpendek setelah command /short"
	}

	apiURL := "https://api.tinyurl.com/create"
	apiKey := strings.TrimSpace(os.Getenv("TINYURL_API_KEY"))
	if apiKey != "" {
		apiURL += "?api_token=" + url.QueryEscape(apiKey)
	}

	payload, _ := json.Marshal(map[string]string{
		"url":         targetURL,
		"domain":      "tinyurl.com",
		"description": "shortened by bot",
	})

	req, err := httpNewRequest("POST", apiURL, payload)
	if err != nil {
		log.Printf("Shortlink request failed: %v", err)
		return "Maaf, terjadi kesalahan saat membuat shortlink."
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		// Fallback tanpa API key (perilaku Go lama yang berfungsi)
		if short, fbErr := downloadURL("https://tinyurl.com/api-create.php?url=" + url.QueryEscape(targetURL)); fbErr == nil {
			if s := strings.TrimSpace(string(short)); strings.HasPrefix(s, "http") {
				return fmt.Sprintf("✨ Link pendek berhasil dibuat!\n\n🔗 %s\n\n %s", s, h.GetBotMenu())
			}
		}
		log.Printf("Shortlink error: %v", err)
		return "Maaf, terjadi kesalahan saat membuat shortlink."
	}
	defer resp.Body.Close()

	var data struct {
		Data struct {
			TinyURL string `json:"tiny_url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.Data.TinyURL == "" {
		return "Maaf, tidak dapat membuat shortlink untuk URL tersebut."
	}

	return fmt.Sprintf("✨ Link pendek berhasil dibuat!\n\n🔗 %s\n\n %s", data.Data.TinyURL, h.GetBotMenu())
}

// ---------------------------------------------------------------- /wiki

func (h *CommandHandler) handleWikipedia(body string) string {
	query := strings.TrimSpace(body[len("/wiki"):])
	if query == "" {
		return "❌ Silakan masukkan topik yang ingin dicari setelah command /wiki\n\nContoh:\n/wiki Albert Einstein\n/wiki Python programming\n/wiki Jakarta"
	}

	page, language, err := searchWikipediaPage(query, "id")
	if err != nil {
		log.Printf("Wikipedia search failed: %v", err)
		return "❌ Maaf, terjadi kesalahan saat mencari di Wikipedia. Silakan coba lagi nanti."
	}
	if page == nil {
		page, language, err = searchWikipediaPage(query, "en")
		if err != nil {
			log.Printf("Wikipedia EN search failed: %v", err)
			return "❌ Maaf, terjadi kesalahan saat mencari di Wikipedia. Silakan coba lagi nanti."
		}
	}
	if page == nil {
		return fmt.Sprintf("❌ Tidak ada hasil untuk pencarian: \"%s\"\n\nTidak ditemukan di Wikipedia Indonesia maupun Wikipedia Inggris.\nSilakan coba dengan topik lain.", query)
	}

	extract := page.Extract
	if len(extract) > 800 {
		extract = extract[:800] + "..."
	}

	var b strings.Builder
	fmt.Fprintf(&b, "📚 *%s*\n", page.Title)
	fmt.Fprintf(&b, "🌐 (%s Wikipedia)\n\n", language)
	if extract != "" {
		fmt.Fprintf(&b, "%s\n\n", extract)
	} else {
		b.WriteString("[Konten tidak tersedia]\n\n")
	}
	fmt.Fprintf(&b, "🔗 Read more:\n%s", page.URL)
	return b.String()
}

type wikiPage struct {
	Title   string
	Extract string
	URL     string
}

func searchWikipediaPage(query, language string) (*wikiPage, string, error) {
	baseURL := "https://id.wikipedia.org/w/api.php"
	label := "Indonesia"
	if language == "en" {
		baseURL = "https://en.wikipedia.org/w/api.php"
		label = "English"
	}

	searchURL := fmt.Sprintf("%s?action=query&format=json&srsearch=%s&list=search&srlimit=3&srwhat=text&utf8=1",
		baseURL, url.QueryEscape(query))
	data, err := downloadURL(searchURL)
	if err != nil {
		return nil, label, err
	}

	var searchRes struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(data, &searchRes); err != nil {
		return nil, label, err
	}
	if len(searchRes.Query.Search) == 0 {
		return nil, label, nil
	}

	title := searchRes.Query.Search[0].Title
	contentURL := fmt.Sprintf("%s?action=query&format=json&titles=%s&prop=extracts|info&explaintext=true&exintro=true&exlimit=1&inprop=url&redirects=true",
		baseURL, url.QueryEscape(title))
	content, err := downloadURL(contentURL)
	if err != nil {
		return nil, label, err
	}

	var contentRes struct {
		Query struct {
			Pages map[string]struct {
				Missing      *string `json:"missing"`
				Extract      string  `json:"extract"`
				CanonicalURL string  `json:"canonicalurl"`
				Title        string  `json:"title"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(content, &contentRes); err != nil {
		return nil, label, err
	}

	for _, p := range contentRes.Query.Pages {
		if p.Missing != nil {
			continue
		}
		pageTitle := p.Title
		if pageTitle == "" {
			pageTitle = title
		}
		pageURL := p.CanonicalURL
		if pageURL == "" {
			pageURL = fmt.Sprintf("https://%s.wikipedia.org/wiki/%s", language, url.PathEscape(strings.ReplaceAll(pageTitle, " ", "_")))
		}
		return &wikiPage{Title: pageTitle, Extract: p.Extract, URL: pageURL}, label, nil
	}

	return nil, label, nil
}
