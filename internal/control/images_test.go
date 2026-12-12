package control

import (
	"agentteam/internal/relay"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testImageURL(t *testing.T, large bool) string {
	t.Helper()
	side := 4
	if large {
		side = 512
	}
	im := image.NewNRGBA(image.Rect(0, 0, side, side))
	var v uint32 = 12345
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			v ^= v << 13
			v ^= v >> 17
			v ^= v << 5
			im.SetNRGBA(x, y, color.NRGBA{R: byte(v), G: byte(v >> 8), B: byte(v >> 16), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}
func TestImagesValidateScopeRetentionAndCleanup(t *testing.T) {
	s, hs := testServer(t)
	alice := browser(t, hs.URL, "alice-media")
	bob := browser(t, hs.URL, "bob-media")
	var enrolled struct {
		ID string `json:"device_id"`
	}
	alice.call("POST", "/api/devices", map[string]any{}, 201, &enrolled)
	s.store.mu.Lock()
	d := *s.store.data.Devices[enrolled.ID]
	key := threadKey(d.ID, "chat")
	s.store.data.Threads[key] = &Thread{ID: "chat", DeviceID: d.ID, Group: d.Group, Status: "idle"}
	s.store.mu.Unlock()
	url := testImageURL(t, false)
	refs, inputs, err := s.prepareImages(d, "chat", []imageInput{{DataURL: url, Name: "test.png"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 1 || len(refs) != 1 {
		t.Fatal("image missing")
	}
	endpoint := "/api/threads/" + d.ID + "/chat/images/" + refs[0].ID
	get := func(client *http.Client, want int) {
		t.Helper()
		resp, err := client.Get(hs.URL + endpoint)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("image HTTP %d want %d: %s", resp.StatusCode, want, raw)
		}
		if want == 200 && resp.Header.Get("Content-Type") != "image/png" {
			t.Fatal("wrong MIME")
		}
	}
	get(alice.client, 200)
	get(bob.client, 404)
	get(http.DefaultClient, 401)
	for _, invalid := range []string{"https://127.0.0.1/private", "file:///etc/passwd", "data:image/svg+xml;base64,PHN2Zz4=", "data:image/png;base64,aGVsbG8=", url + "!"} {
		if _, _, err = s.prepareImages(d, "chat", []imageInput{{DataURL: invalid}}); err == nil {
			t.Fatal("invalid image accepted")
		}
	}
	if _, _, err = s.prepareImages(d, "chat", make([]imageInput, 5)); err == nil {
		t.Fatal("too many images accepted")
	}
	tmsg := Thread{Messages: []ChatMessage{{ID: "image-only", Role: "user", Images: refs}}}
	w := httptest.NewRecorder()
	s.writeThreadView(w, httptest.NewRequest("GET", "/", nil), tmsg)
	if strings.Contains(w.Body.String(), "base64") || !strings.Contains(w.Body.String(), refs[0].ID) {
		t.Fatal("image bytes entered transcript")
	}
	path := filepath.Join(s.mediaDir(d.Group, d.ID, "chat"), refs[0].ID+".img")
	old := time.Now().Add(-31 * 24 * time.Hour)
	_ = os.Chtimes(path, old, old)
	get(alice.client, 404)
	s.pruneImages(true)
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired image retained")
	}
	_, _, err = s.prepareImages(d, "chat", []imageInput{{DataURL: url}})
	if err != nil {
		t.Fatal(err)
	}
	alice.call("DELETE", "/api/devices/"+d.ID, nil, 200, nil)
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("device media retained")
	}
	get(alice.client, 404)
}
func TestImageOnlyNativeMessageAndLiveEventPreserveRefs(t *testing.T) {
	url := testImageURL(t, false)
	var n nativeThread
	raw := `{"id":"chat","turns":[{"id":"turn","items":[{"id":"user","type":"userMessage","content":[{"type":"image","url":` + string(mustJSON(url)) + `}]}]}]}`
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		t.Fatal(err)
	}
	messages := nativeMessages(n)
	if len(messages) != 1 || len(messages[0].Images) != 1 || messages[0].Images[0].ID != hashToken(url) {
		t.Fatal("image-only native message lost")
	}
	s, _ := testServer(t)
	d := Device{ID: "pc", Group: "alice"}
	a := &app{done: make(chan struct{})}
	rt := s.runtime(d.ID)
	rt.mu.Lock()
	rt.app = a
	rt.mu.Unlock()
	s.store.mu.Lock()
	s.store.data.Threads["pc/chat"] = &Thread{ID: "chat", Group: d.Group, DeviceID: d.ID, Messages: []ChatMessage{{ID: "request", Role: "user", TurnID: "turn", Images: []ChatImage{{ID: hashToken(url), Name: "original.png"}}}}}
	s.store.mu.Unlock()
	event := `{"threadId":"chat","turnId":"turn","item":{"id":"official","type":"userMessage","content":[{"type":"image","agentteamImageId":"` + hashToken(url) + `"}]}}`
	s.appEvent(d, a, relay.Message{Method: "item/completed", Params: json.RawMessage(event)})
	s.store.mu.Lock()
	got := s.store.data.Threads["pc/chat"].Messages
	s.store.mu.Unlock()
	if len(got) != 1 || got[0].ID != "official" || got[0].Images[0].Name != "original.png" {
		t.Fatal("image references lost or duplicated on event")
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
