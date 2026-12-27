package handler

import "testing"

func TestParseAutoDownloadVideo(t *testing.T) {
	title, medias, err := parseAutoDownload([]byte(`{"ok":true,"type":"video","download_url":"https://cdn.example/v.mp4","caption":"halo"}`))
	if err != nil || title != "halo" || len(medias) != 1 || medias[0].Type != "video" || medias[0].URL != "https://cdn.example/v.mp4" {
		t.Fatalf("parseAutoDownload video = %q %+v %v", title, medias, err)
	}
}

func TestParseAutoDownloadAlbum(t *testing.T) {
	_, medias, err := parseAutoDownload([]byte(`{"ok":true,"type":"album","items":[{"type":"image","download_url":"https://cdn.example/1.jpg"},{"type":"video","url":"https://cdn.example/2.mp4"}]}`))
	if err != nil || len(medias) != 2 || medias[1].URL != "https://cdn.example/2.mp4" {
		t.Fatalf("parseAutoDownload album = %+v %v", medias, err)
	}
}

func TestParseAutoDownloadNotOK(t *testing.T) {
	if _, _, err := parseAutoDownload([]byte(`{"ok":false}`)); err == nil {
		t.Fatal("ok=false harus error agar fallback berikutnya dicoba")
	}
}

func TestParseSocialAllInOneFiltersAudio(t *testing.T) {
	title, medias, err := parseSocialAllInOne([]byte(`{"error":false,"title":"Judul","medias":[{"url":"https://cdn.example/hd.mp4","type":"video","quality":"HD"},{"url":"https://cdn.example/sd.mp4","type":"video","quality":"SD"},{"url":"https://cdn.example/a.mp3","type":"audio","quality":"Audio"}]}`))
	if err != nil || title != "Judul" || len(medias) != 2 || medias[0].Quality != "HD" {
		t.Fatalf("parseSocialAllInOne = %q %+v %v", title, medias, err)
	}
}

func TestFallbackURLPatterns(t *testing.T) {
	for _, u := range []string{
		"https://www.facebook.com/watch/?v=123",
		"https://fb.watch/abc123/",
		"https://m.facebook.com/reel/123",
	} {
		if !facebookURLPattern.MatchString(u) {
			t.Errorf("facebook pattern tidak match %s", u)
		}
	}
	if !instagramURLPattern.MatchString("https://www.instagram.com/reels/xyz/") {
		t.Error("instagram /reels/ tidak terdeteksi")
	}
}
