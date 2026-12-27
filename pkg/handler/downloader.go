package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"regexp"
	"strings"

	"wa.me-bot/pkg/rapidapi"

	"go.mau.fi/whatsmeow/types/events"
)

var (
	youtubePattern      = regexp.MustCompile(`https?://(www\.)?(youtube\.com/watch\?v=[\w-]+|youtu\.be/[\w-]+|youtube\.com/shorts/[\w-]+)`)
	facebookURLPattern  = regexp.MustCompile(`https?://(www\.|m\.)?(facebook\.com|fb\.watch)/.+`)
	instagramURLPattern = regexp.MustCompile(`https?://(www\.)?instagram\.com/(p|reel|reels|tv)/[\w-]+`)
	twitterURLPattern   = regexp.MustCompile(`https?://((?:x|twitter)\.com)/.+`)
	pixeldrainPattern   = regexp.MustCompile(`https?://(www\.)?pixeldrain\.com/(u|l)/[\w-]+`)
	subscribePattern    = regexp.MustCompile(`(?i)^/(subscribe|subs)\s+\S`)
	unsubscribePattern  = regexp.MustCompile(`(?i)^/(unsubscribe|unsubs)\s+\S`)
)

// ---------------------------------------------------------------- Fallback downloader
//
// Urutan fallback untuk Facebook & Instagram bila API primary gagal
// (mis. kuota habis / HTTP 429):
//  1. Auto download all in one (coder2077) — kuota free terbesar
//  2. Social Download All In One — API lama yang sudah dipakai Twitter/X

type fallbackMedia struct {
	Type    string
	Quality string
	URL     string
}

func parseAutoDownload(resp []byte) (string, []fallbackMedia, error) {
	var res struct {
		OK          bool   `json:"ok"`
		Type        string `json:"type"`
		DownloadURL string `json:"download_url"`
		Caption     string `json:"caption"`
		Items       []struct {
			Type        string `json:"type"`
			DownloadURL string `json:"download_url"`
			URL         string `json:"url"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp, &res); err != nil {
		return "", nil, err
	}
	if !res.OK {
		return "", nil, fmt.Errorf("auto download: ok=false")
	}
	var medias []fallbackMedia
	for _, item := range res.Items {
		u := item.DownloadURL
		if u == "" {
			u = item.URL
		}
		if u == "" {
			continue
		}
		t := item.Type
		if t == "" {
			t = res.Type
		}
		medias = append(medias, fallbackMedia{Type: t, URL: u})
	}
	if len(medias) == 0 && res.DownloadURL != "" {
		medias = append(medias, fallbackMedia{Type: res.Type, URL: res.DownloadURL})
	}
	if len(medias) == 0 {
		return "", nil, fmt.Errorf("auto download: tidak ada download_url")
	}
	return res.Caption, medias, nil
}

func parseSocialAllInOne(resp []byte) (string, []fallbackMedia, error) {
	var res struct {
		Error  bool   `json:"error"`
		Title  string `json:"title"`
		Medias []struct {
			URL     string `json:"url"`
			Type    string `json:"type"`
			Quality string `json:"quality"`
		} `json:"medias"`
	}
	if err := json.Unmarshal(resp, &res); err != nil {
		return "", nil, err
	}
	if res.Error {
		return "", nil, fmt.Errorf("social download all in one: error=true")
	}
	var medias []fallbackMedia
	for _, m := range res.Medias {
		// Track audio-only (mis. m4a/mp3 pendamping video) bukan media utama.
		if m.URL == "" || m.Type == "audio" {
			continue
		}
		medias = append(medias, fallbackMedia{Type: m.Type, Quality: m.Quality, URL: m.URL})
	}
	if len(medias) == 0 {
		return "", nil, fmt.Errorf("social download all in one: tidak ada media")
	}
	return res.Title, medias, nil
}

func (h *CommandHandler) fetchAutoDownload(rawURL string) (string, []fallbackMedia, error) {
	headers := map[string]string{
		"x-rapidapi-host": "instagram-tiktok-youtube-downloader.p.rapidapi.com",
	}
	apiURL := fmt.Sprintf("https://instagram-tiktok-youtube-downloader.p.rapidapi.com/fetch?url=%s", url.QueryEscape(rawURL))
	resp, err := h.rapidKeys.DoRequestWithRotation("GET", apiURL, headers, nil)
	if err != nil {
		return "", nil, err
	}
	return parseAutoDownload(resp)
}

func (h *CommandHandler) fetchSocialAllInOne(rawURL string) (string, []fallbackMedia, error) {
	headers := map[string]string{
		"x-rapidapi-host": "social-download-all-in-one.p.rapidapi.com",
		"Content-Type":    "application/json",
	}
	payload, _ := json.Marshal(map[string]string{"url": rawURL})
	resp, err := h.rapidKeys.DoRequestWithRotation("POST", "https://social-download-all-in-one.p.rapidapi.com/v1/social/autolink", headers, payload)
	if err != nil {
		return "", nil, err
	}
	return parseSocialAllInOne(resp)
}

// fetchDownloadFallback mencoba Auto download all in one dulu, lalu
// Social Download All In One. Error terakhir dikembalikan apa adanya
// agar pemanggil bisa membedakan ErrAllKeysExhausted.
func (h *CommandHandler) fetchDownloadFallback(rawURL string) (string, []fallbackMedia, error) {
	title, medias, err := h.fetchAutoDownload(rawURL)
	if err == nil && len(medias) > 0 {
		return title, medias, nil
	}
	log.Printf("Auto download fallback failed: %v", err)

	title, medias, err = h.fetchSocialAllInOne(rawURL)
	if err == nil && len(medias) > 0 {
		return title, medias, nil
	}
	log.Printf("Social download all in one fallback failed: %v", err)
	return "", nil, err
}

func formatInstagramMedias(medias []fallbackMedia) string {
	if len(medias) == 1 {
		m := medias[0]
		mediaType := "📷 Image"
		if m.Type == "video" {
			mediaType = "🎥 Video"
		}
		quality := ""
		if m.Quality != "" {
			quality = fmt.Sprintf(" (%s)", m.Quality)
		}
		return fmt.Sprintf("*Instagram Download*\n\n%s%s\n\nSilakan klik *Baca selengkapnya* terlebih dahulu di bawah ini\n_Link Download_:\n%s",
			mediaType, quality, m.URL)
	}

	out := fmt.Sprintf("*Instagram Download*\n\n📦 Ditemukan %d media:\n\n", len(medias))
	for i, m := range medias {
		mediaType := "📷 Image"
		if m.Type == "video" {
			mediaType = "🎥 Video"
		}
		quality := ""
		if m.Quality != "" {
			quality = fmt.Sprintf(" (%s)", m.Quality)
		}
		out += fmt.Sprintf("%d. %s%s\n   %s\n\n", i+1, mediaType, quality, m.URL)
	}
	out += "_Silakan klik Baca selengkapnya untuk melihat semua link_"
	return out
}

// ---------------------------------------------------------------- YouTube

func (h *CommandHandler) handleYouTubeDownload(evt *events.Message, body string) {
	rawURL := youtubePattern.FindString(body)
	if rawURL == "" {
		return
	}

	h.reply(evt, "Video sedang diproses...")

	headers := map[string]string{
		"x-rapidapi-host": "social-media-video-downloader.p.rapidapi.com",
	}
	apiURL := fmt.Sprintf("https://social-media-video-downloader.p.rapidapi.com/smvd/get/youtube?url=%s", url.QueryEscape(rawURL))

	resp, err := h.rapidKeys.DoRequestWithRotation("GET", apiURL, headers, nil)
	if err != nil {
		if errors.Is(err, rapidapi.ErrAllKeysExhausted) {
			h.reply(evt, aiRateLimitText)
			return
		}
		log.Printf("YouTube request failed: %v", err)
		h.reply(evt, "Terjadi kesalahan saat mencoba mengunduh video.")
		return
	}

	var ytRes struct {
		Success bool   `json:"success"`
		Title   string `json:"title"`
		Author  struct {
			Name string `json:"name"`
		} `json:"author"`
		Stats struct {
			LengthSeconds int `json:"lengthSeconds"`
		} `json:"stats"`
		Links []struct {
			Quality string `json:"quality"`
			Height  int    `json:"height"`
			Link    string `json:"link"`
		} `json:"links"`
	}
	if err := json.Unmarshal(resp, &ytRes); err != nil {
		h.reply(evt, "Terjadi kesalahan saat mencoba mengunduh video.")
		return
	}

	if !ytRes.Success {
		h.reply(evt, "Maaf, tidak dapat memproses video YouTube tersebut.")
		return
	}

	type ytLink struct {
		Quality string `json:"quality"`
		Height  int    `json:"height"`
		Link    string `json:"link"`
	}
	var videoLinks []ytLink
	for _, l := range ytRes.Links {
		if strings.Contains(l.Quality, "video_render") {
			videoLinks = append(videoLinks, ytLink(l))
		}
	}

	var selected *ytLink
	for _, res := range []string{"720p", "480p", "360p"} {
		for i := range videoLinks {
			if strings.Contains(videoLinks[i].Quality, res) {
				selected = &videoLinks[i]
				break
			}
		}
		if selected != nil {
			break
		}
	}

	if selected == nil {
		h.reply(evt, "Maaf, tidak dapat menemukan video dengan kualitas yang diinginkan.")
		return
	}

	seconds := ytRes.Stats.LengthSeconds
	replyText := fmt.Sprintf("*%s*\n\nUploader: %s\nDurasi: %d:%02d\nResolusi: %dp\n\nLink Download:\n%s",
		ytRes.Title, ytRes.Author.Name, seconds/60, seconds%60, selected.Height, selected.Link)
	h.reply(evt, replyText)
}

// ---------------------------------------------------------------- Instagram

func (h *CommandHandler) handleInstagram(evt *events.Message, body string) string {
	rawURL := instagramURLPattern.FindString(body)
	if rawURL == "" {
		return ""
	}

	if err := h.reply(evt, "Video sedang diproses..."); err != nil {
		log.Printf("Failed to send loading message: %v", err)
	}

	headers := map[string]string{
		"x-rapidapi-host": "instagram-downloader-download-instagram-stories-videos4.p.rapidapi.com",
	}
	apiURL := fmt.Sprintf("https://instagram-downloader-download-instagram-stories-videos4.p.rapidapi.com/convert?url=%s", url.QueryEscape(rawURL))

	resp, err := h.rapidKeys.DoRequestWithRotation("GET", apiURL, headers, nil)
	if err == nil {
		var igRes struct {
			Media []struct {
				Type    string `json:"type"`
				Quality string `json:"quality"`
				URL     string `json:"url"`
			} `json:"media"`
		}
		if json.Unmarshal(resp, &igRes) == nil && len(igRes.Media) > 0 {
			medias := make([]fallbackMedia, 0, len(igRes.Media))
			for _, m := range igRes.Media {
				if m.URL != "" {
					medias = append(medias, fallbackMedia{Type: m.Type, Quality: m.Quality, URL: m.URL})
				}
			}
			if len(medias) > 0 {
				return formatInstagramMedias(medias)
			}
		}
		log.Printf("Instagram primary kosong/tidak valid, mencoba fallback")
	} else {
		log.Printf("Instagram primary failed, mencoba fallback: %v", err)
	}

	_, medias, ferr := h.fetchDownloadFallback(rawURL)
	if ferr == nil && len(medias) > 0 {
		return formatInstagramMedias(medias)
	}
	if errors.Is(ferr, rapidapi.ErrAllKeysExhausted) || errors.Is(err, rapidapi.ErrAllKeysExhausted) {
		return "Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti."
	}
	return "Terjadi kesalahan saat mencoba mengunduh konten."
}

// ---------------------------------------------------------------- Facebook

func (h *CommandHandler) handleFacebook(evt *events.Message, body string) {
	rawURL := facebookURLPattern.FindString(body)
	if rawURL == "" {
		return
	}

	h.reply(evt, "Sedang memproses video...")

	headers := map[string]string{
		"x-rapidapi-host": "facebook-reel-and-video-downloader.p.rapidapi.com",
	}
	apiURL := fmt.Sprintf("https://facebook-reel-and-video-downloader.p.rapidapi.com/app/main.php?url=%s", url.QueryEscape(rawURL))

	resp, err := h.rapidKeys.DoRequestWithRotation("GET", apiURL, headers, nil)
	if err == nil {
		var fbRes struct {
			Success bool              `json:"success"`
			Title   string            `json:"title"`
			Links   map[string]string `json:"links"`
			Media   []struct {
				HDURL string `json:"hd_url"`
				SDURL string `json:"sd_url"`
			} `json:"media"`
		}
		if json.Unmarshal(resp, &fbRes) == nil && fbRes.Success {
			videoURL := fbRes.Links["Download High Quality"]
			if videoURL == "" {
				videoURL = fbRes.Links["Download Low Quality"]
			}
			if videoURL == "" && len(fbRes.Media) > 0 {
				videoURL = fbRes.Media[0].HDURL
				if videoURL == "" {
					videoURL = fbRes.Media[0].SDURL
				}
			}
			if videoURL != "" {
				h.replyFacebookVideo(evt, fbRes.Title, videoURL)
				return
			}
		}
		log.Printf("Facebook primary kosong/tidak valid, mencoba fallback")
	} else {
		log.Printf("Facebook primary failed, mencoba fallback: %v", err)
	}

	title, medias, ferr := h.fetchDownloadFallback(rawURL)
	if ferr == nil && len(medias) > 0 {
		// Media pertama adalah kualitas terbaik (HD) pada kedua API fallback.
		h.replyFacebookVideo(evt, title, medias[0].URL)
		return
	}
	if errors.Is(ferr, rapidapi.ErrAllKeysExhausted) || errors.Is(err, rapidapi.ErrAllKeysExhausted) {
		h.reply(evt, aiRateLimitText)
		return
	}
	h.reply(evt, "Terjadi kesalahan saat mencoba mengunduh atau mengirim video.")
}

func (h *CommandHandler) replyFacebookVideo(evt *events.Message, title, videoURL string) {
	titleText := ""
	trimmed := strings.TrimSpace(title)
	if trimmed != "" && trimmed != "Facebook" && trimmed != "- Facebook Reel" && trimmed != "Tidak ada judul" {
		if runes := []rune(trimmed); len(runes) > 200 {
			trimmed = string(runes[:200]) + "…"
		}
		titleText = fmt.Sprintf("Judul: _%s_\n\n", trimmed)
	}
	h.reply(evt, fmt.Sprintf("%sSilakan klik *Baca Selengkapnya* terlebih dahulu untuk mengunduh video melalui link ini:\n %s", titleText, videoURL))
}

// ---------------------------------------------------------------- Twitter / X

func (h *CommandHandler) handleTwitter(evt *events.Message, body string) {
	h.reply(evt, "Video sedang diproses...")

	headers := map[string]string{
		"x-rapidapi-host": "social-download-all-in-one.p.rapidapi.com",
		"Content-Type":    "application/json",
	}
	payload, _ := json.Marshal(map[string]string{"url": body})

	resp, err := h.rapidKeys.DoRequestWithRotation("POST", "https://social-download-all-in-one.p.rapidapi.com/v1/social/autolink", headers, payload)
	if err != nil {
		if errors.Is(err, rapidapi.ErrAllKeysExhausted) {
			h.reply(evt, aiRateLimitText)
			return
		}
		log.Printf("Twitter request failed: %v", err)
		h.reply(evt, "Maaf, terjadi kesalahan saat memproses video Twitter.")
		return
	}

	var twRes struct {
		Error  bool   `json:"error"`
		Title  string `json:"title"`
		Author string `json:"author"`
		Medias []struct {
			URL string `json:"url"`
		} `json:"medias"`
	}
	if err := json.Unmarshal(resp, &twRes); err != nil {
		h.reply(evt, "Maaf, terjadi kesalahan saat memproses video Twitter.")
		return
	}

	if twRes.Error || len(twRes.Medias) == 0 {
		h.reply(evt, "Maaf, tidak dapat menemukan video Twitter tersebut.")
		return
	}

	caption := ""
	if twRes.Title != "" {
		caption = fmt.Sprintf("\n📝 Caption: %s", twRes.Title)
	}
	author := ""
	if twRes.Author != "" {
		author = fmt.Sprintf("\n👤 Author: @%s", twRes.Author)
	}

	h.reply(evt, fmt.Sprintf("✨ Video Twitter berhasil ditemukan!%s%s\n\n🎥 Link video:\n%s", author, caption, twRes.Medias[0].URL))
}

// ---------------------------------------------------------------- Pixeldrain

func (h *CommandHandler) handlePixeldrain(evt *events.Message, body string) {
	baseURL := os.Getenv("API_URL")
	if baseURL == "" {
		h.reply(evt, "Maaf, terjadi kesalahan saat memproses link Pixeldrain.")
		return
	}

	apiURL := fmt.Sprintf("%s/downloader/pixeldrain?url=%s", strings.TrimRight(baseURL, "/"), url.QueryEscape(body))
	data, err := downloadURL(apiURL)
	if err != nil {
		log.Printf("Pixeldrain request failed: %v", err)
		h.reply(evt, "Maaf, terjadi kesalahan saat memproses link Pixeldrain.")
		return
	}

	var pd struct {
		Filename  string `json:"filename"`
		FilesizeH string `json:"filesizeH"`
		Filetype  string `json:"filetype"`
		URL       string `json:"url"`
	}
	if err := json.Unmarshal(data, &pd); err != nil {
		h.reply(evt, "Maaf, terjadi kesalahan saat memproses link Pixeldrain.")
		return
	}

	h.reply(evt, fmt.Sprintf("*File Pixeldrain ditemukan!*\n\n📁 Nama File: %s\n📊 Ukuran: %s\n📎 Tipe File: %s\n\n🔗 Link Download:\n%s",
		pd.Filename, pd.FilesizeH, pd.Filetype, pd.URL))
}
