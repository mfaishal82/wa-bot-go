package handler

import (
	"strings"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

// Menu harus identik byte-per-byte dengan handlers/menuHandler.js di branch main.
func TestMenuMatchesLegacy(t *testing.T) {
	t.Setenv("OWNER_PORTFOLIO_URL", "https://example.com/")
	t.Setenv("OWNER_GITHUB_URL", "https://github.com/example")
	h := &CommandHandler{}
	expected := "\nList perintah:\n" +
		"1. ```/bot``` (masukkan pertanyaan yg ingin ditanyakan ke AI)\n" +
		"2. ```/draw``` (masukkan prompt gambar yg ingin dibuatkan oleh AI)\n" +
		"3. ```/azan <kota>``` (cek jadwal shalat & subscribe untuk mendapatkan notifikasi)\n" +
		"4. ```/short``` (masukkan URL yang ingin diperpendek)\n" +
		"5. ```/qr``` (buat QR code dari text atau URL)\n" +
		"6. ```/wiki``` (cari informasi di Wikipedia)\n" +
		"7. ```/pdf``` (kirim file gambar JPG/PNG untuk dikonversi ke PDF)\n" +
		"8. ```/jpg``` (kirim file PDF untuk dikonversi ke JPG)\n" +
		"9. ```/upload``` (upload gambar ke cloud storage dan dapatkan link/ URL - _kirim gambar dengan caption /upload atau ketik /upload untuk mode batch_)\n" +
		"10. Youtube/Instagram/Facebook/Linkedin video downloader. Langsung kirim linknya yg ingin didownload.\n" +
		"11. ...Fitur lainnya menyusul🚀\n\n" +
		"Kunjungi web portfolio sederhana saya di: https://example.com/ atau github saya https://github.com/example\n" +
		"Terima kasih!"

	if got := h.GetBotMenu(); got != expected {
		t.Errorf("menu tidak identik dengan legacy\n got: %q\nwant: %q", got, expected)
	}
	if len(h.GetBotMenu()) != 904 {
		t.Logf("panjang menu berubah: %d karakter (legacy 904)", len(h.GetBotMenu()))
	}
}

func TestFormatIndonesianDate(t *testing.T) {
	d := time.Date(2026, time.November, 21, 10, 0, 0, 0, time.Local)
	if got := formatIndonesianDate(d); got != "Sabtu, 21 November 2026" {
		t.Errorf("formatIndonesianDate = %q", got)
	}
	if got := formatIndonesianDateShort(d); got != "21 November 2026" {
		t.Errorf("formatIndonesianDateShort = %q", got)
	}
}

func TestExtractText(t *testing.T) {
	cases := []struct {
		name string
		msg  *waProto.Message
		want string
	}{
		{"conversation", &waProto.Message{Conversation: proto.String("halo")}, "halo"},
		{"extended", &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("/menu")}}, "/menu"},
		{"image caption", &waProto.Message{ImageMessage: &waProto.ImageMessage{Caption: proto.String("/upload")}}, "/upload"},
		{"document caption", &waProto.Message{DocumentMessage: &waProto.DocumentMessage{Caption: proto.String("/pdf")}}, "/pdf"},
		{"nil", nil, ""},
	}

	for _, c := range cases {
		if got := extractText(c.msg); got != c.want {
			t.Errorf("%s: extractText = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMessageHasMedia(t *testing.T) {
	if messageHasMedia(&waProto.Message{Conversation: proto.String("hi")}) {
		t.Error("teks biasa tidak boleh dianggap media")
	}
	if !messageHasMedia(&waProto.Message{ImageMessage: &waProto.ImageMessage{}}) {
		t.Error("image harus dianggap media")
	}
	if !messageHasMedia(&waProto.Message{DocumentMessage: &waProto.DocumentMessage{}}) {
		t.Error("document harus dianggap media")
	}
}

func TestPatternRouting(t *testing.T) {
	if !youtubePattern.MatchString("cek https://youtu.be/abc123 ya") {
		t.Error("youtube shorts/youtu.be tidak terdeteksi")
	}
	if !instagramURLPattern.MatchString("https://www.instagram.com/reel/xyz/") {
		t.Error("instagram reel tidak terdeteksi")
	}
	if !twitterURLPattern.MatchString("https://x.com/user/status/1") {
		t.Error("twitter/x tidak terdeteksi")
	}
	if !pixeldrainPattern.MatchString("https://pixeldrain.com/u/abcd") {
		t.Error("pixeldrain tidak terdeteksi")
	}
	if facebookURLPattern.MatchString("https://example.com/foo") {
		t.Error("facebook pattern terlalu longgar")
	}
	if !subscribePattern.MatchString("/subscribe Jakarta") {
		t.Error("subscribe pattern gagal")
	}
	if subscribePattern.MatchString("/subscribe") {
		t.Error("subscribe tanpa kota tidak boleh match")
	}
}

func TestStripMentions(t *testing.T) {
	got := stripMentions("@628123456789 /menu", []string{"628123456789@s.whatsapp.net"})
	if strings.TrimSpace(got) != "/menu" {
		t.Errorf("stripMentions = %q", got)
	}
}

func TestImageExt(t *testing.T) {
	cases := map[string]string{
		"image/jpeg": "jpg",
		"image/jpg":  "jpg",
		"image/png":  "png",
		"image/gif":  "gif",
	}
	for in, want := range cases {
		if got := imageExt(in); got != want {
			t.Errorf("imageExt(%q) = %q, want %q", in, got, want)
		}
	}
}

// Mention di grup bisa datang dalam bentuk PN, LID, atau dengan sufiks device.
// Setelah stripMentions, sisa body harus tetap dikenali sebagai perintah.
func TestStripLeadingMentions(t *testing.T) {
	cases := map[string]string{
		"@6281234567890 /azan bogor":          "/azan bogor",
		"@6281234567890:75 /subs Bogor":       "/subs Bogor",
		"@45041439490192 /azan Jakarta":       "/azan Jakarta",
		"@+628123456789 /azan Bandung":        "/azan Bandung",
		"@OwnerName /azan bogor":              "/azan bogor",
		"@Owner Name /subs Bogor":             "@Owner Name /subs Bogor",
		"@6281234567890 @6289876543210 /menu": "/menu",
		"/azan bogor":                         "/azan bogor",
		"@OwnerName halo apa kabar":           "@OwnerName halo apa kabar",
	}
	for input, want := range cases {
		if got := stripLeadingMentions(input); got != want {
			t.Errorf("stripLeadingMentions(%q) = %q, want %q", input, got, want)
		}
	}
}
