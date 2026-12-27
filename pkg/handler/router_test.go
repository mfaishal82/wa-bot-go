package handler

import (
	"strings"
	"testing"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type capture struct {
	chat types.JID
	text []string
}

func newTestHandler() (*CommandHandler, *capture) {
	cap := &capture{}
	h := NewCommandHandler(nil, nil, "bot1")
	h.testSink = func(chat types.JID, text string) {
		cap.chat = chat
		cap.text = append(cap.text, text)
	}
	return h, cap
}

func buildEvent(id string, chat types.JID, body string) *events.Message {
	evt := &events.Message{Message: &waProto.Message{Conversation: proto.String(body)}}
	evt.Info.ID = types.MessageID(id)
	evt.Info.Chat = chat
	evt.Info.Sender = chat
	evt.Info.IsGroup = chat.Server == types.GroupServer
	return evt
}

func textEvent(chat types.JID, body string) *events.Message {
	return buildEvent("TESTMSG1", chat, body)
}

func directEvent(body string) *events.Message {
	return buildEvent("TESTMSG:"+body, types.NewJID("628123456789", types.DefaultUserServer), body)
}

func TestGreetingsAndMenuParity(t *testing.T) {
	t.Setenv("OWNER_NAME", "Test Owner")
	t.Setenv("OWNER_ALIASES", "owner,test owner")
	cases := []struct {
		body string
		want string
	}{
		{"Hello", "Hello! How can I assist you today?\n"},
		{"how are you?", "I am just a bot, but I am here to help you! \n"},
		{"assalamualaikum", "Wa'alaikumussalam! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"},
		{"assalamu'alaikum warahmatullah", "Wa'alaikumussalam! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"},
		{"halo kak owner", "Halo! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"},
		{"Hai Test Owner", "Halo! Ini adalah bot yang menjawab pesan anda secara otomatis.\n"},
	}

	for _, c := range cases {
		h, cap := newTestHandler()
		h.HandleMessage(directEvent(c.body))

		if len(cap.text) != 1 {
			t.Fatalf("%q: expected 1 reply, got %d", c.body, len(cap.text))
		}
		if !strings.HasPrefix(cap.text[0], c.want) {
			t.Errorf("%q: reply %q tidak diawali %q", c.body, cap.text[0], c.want)
		}
		if !strings.Contains(cap.text[0], "List perintah:") {
			t.Errorf("%q: reply harus menyertakan menu", c.body)
		}
	}
}

func TestOfflineCommandReplies(t *testing.T) {
	t.Setenv("ILOVEPDF_PUBLIC_KEY", "test-public")
	t.Setenv("ILOVEPDF_SECRET_KEY", "test-secret")

	cases := []struct {
		body string
		want string
	}{
		{"/menu", "\nList perintah:\n"},
		{"!help", "\nList perintah:\n"},
		{"/short", "Silakan masukkan URL yang ingin diperpendek setelah command /short"},
		{"/qr", "❌ Silakan masukkan text atau URL setelah command /qr"},
		{"/pdf", "❌ Silakan kirimkan file IMAGE untuk dikonversi ke PDF"},
		{"/jpg", "❌ Silakan kirimkan file PDF untuk dikonversi ke JPG"},
		{"/bot", "Tanyakan sesuatu setelah command /bot, contoh:"},
		{"/draw", "Masukkan prompt gambar setelah command /draw."},
		{"/ping", "pong! 🏓 (Go whatsmeow engine)"},
	}

	for _, c := range cases {
		h, cap := newTestHandler()
		h.HandleMessage(directEvent(c.body))

		if len(cap.text) == 0 {
			t.Fatalf("%q: tidak ada balasan", c.body)
		}
		if !strings.HasPrefix(cap.text[0], c.want) {
			t.Errorf("%q: dapat %q, want prefix %q", c.body, cap.text[0], c.want)
		}
	}
}

// Perintah tanpa argumen yang tidak dikenali legacy bot harus dibiarkan tanpa balasan.
func TestSilentForBareSubscribe(t *testing.T) {
	for _, body := range []string{"/subscribe", "/unsubscribe", "/subs", "/unsubs", "halo biasa aja"} {
		h, cap := newTestHandler()
		h.HandleMessage(directEvent(body))
		if len(cap.text) != 0 {
			t.Errorf("%q seharusnya tidak dibalas, tapi dapat %q", body, cap.text)
		}
	}
}

func TestGroupRequiresMention(t *testing.T) {
	group := types.NewJID("120363000000000000", types.GroupServer)

	h, cap := newTestHandler()
	h.HandleMessage(textEvent(group, "/menu"))
	if len(cap.text) != 0 {
		t.Errorf("pesan grup tanpa mention harus diabaikan, dapat %d balasan", len(cap.text))
	}
}

func TestNewsletterAndStatusIgnored(t *testing.T) {
	newsletter := types.NewJID("120363000000000000", types.NewsletterServer)
	h, cap := newTestHandler()
	h.HandleMessage(textEvent(newsletter, "/menu"))
	if len(cap.text) != 0 {
		t.Error("pesan newsletter harus diabaikan")
	}

	status := types.NewJID("status", types.BroadcastServer)
	h2, cap2 := newTestHandler()
	h2.HandleMessage(textEvent(status, "Hello"))
	if len(cap2.text) != 0 {
		t.Error("pesan status harus diabaikan")
	}
}

func TestDedupeSameMessageID(t *testing.T) {
	h, cap := newTestHandler()
	evt := directEvent("/ping")

	h.HandleMessage(evt)
	h.HandleMessage(evt)

	if len(cap.text) != 1 {
		t.Errorf("redelivery pesan yang sama harus diabaikan, dapat %d balasan", len(cap.text))
	}
}

// Akun fallback tetap melayani perintah grup yang mention-nya diketik manual
// ("@OwnerName /azan"), tanpa memicu balasan ganda dari akun lain.
func TestGroupFallbackAccountHandlesTypedMention(t *testing.T) {
	prev := groupFallbackAccount
	groupFallbackAccount = "bot2"
	defer func() { groupFallbackAccount = prev }()

	group := types.NewJID("120363000000000000", types.GroupServer)

	h, first := newTestHandler() // accountID "bot1"
	h.HandleMessage(buildEvent("FB-1", group, "@OwnerName /azan bogor"))
	if len(first.text) != 0 {
		t.Fatalf("akun non-fallback tidak boleh membalas, dapat: %v", first.text)
	}

	second := &capture{}
	h2 := NewCommandHandler(nil, nil, "bot2")
	h2.testSink = func(chat types.JID, text string) {
		second.chat = chat
		second.text = append(second.text, text)
	}
	h2.HandleMessage(buildEvent("FB-2", group, "@OwnerName /azan bogor"))
	if len(second.text) == 0 {
		t.Fatal("akun fallback harus membalas perintah grup")
	}
	if !strings.Contains(second.text[0], "Sedang mengambil data") {
		t.Fatalf("balasan tak terduga: %v", second.text)
	}
}
