package watchparty

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWatchPartyRoomSyncAndChat(t *testing.T) {
	hub := NewHub()
	room := hub.CreateRoom(42, "星际穿越", "第1集", "Alice")
	if len(room.Code) != 6 || room.EpisodeID != 42 {
		t.Fatalf("unexpected room: %+v", room)
	}
	got, ok := hub.GetRoom(room.Code)
	if !ok || got.VideoTitle != "星际穿越" {
		t.Fatalf("get room failed: %+v", got)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.ServeWS(w, r, room.Code, r.URL.Query().Get("nick"))
	}))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	c1, _, err := websocket.DefaultDialer.Dial(wsURL+"?nick=Alice", nil)
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	defer c1.Close()

	// Read initial state on c1
	var initMsg wsEnvelope
	if err := c1.ReadJSON(&initMsg); err != nil || initMsg.Type != "state" {
		t.Fatalf("c1 init state error=%v msg=%+v", err, initMsg)
	}

	c2, _, err := websocket.DefaultDialer.Dial(wsURL+"?nick=Bob", nil)
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	defer c2.Close()

	var c2Init wsEnvelope
	_ = c2.ReadJSON(&c2Init) // state
	var c1Join wsEnvelope
	_ = c1.ReadJSON(&c1Join) // system join notice

	// c1 sends sync play command -> c2 should receive it
	syncCmd, _ := json.Marshal(wsEnvelope{Type: "sync", Action: "play", CurrentTime: 120.5, PlaybackRate: 1.25})
	if err := c1.WriteMessage(websocket.TextMessage, syncCmd); err != nil {
		t.Fatalf("c1 write sync: %v", err)
	}

	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	var recv wsEnvelope
	if err := c2.ReadJSON(&recv); err != nil {
		t.Fatalf("c2 read sync: %v", err)
	}
	if recv.Type != "sync" || !recv.Playing || recv.CurrentTime != 120.5 {
		t.Fatalf("unexpected sync broadcast: %+v", recv)
	}

	// c2 sends chat -> c1 should receive it
	chatCmd, _ := json.Marshal(wsEnvelope{Type: "chat", Text: "这段太燃了"})
	if err := c2.WriteMessage(websocket.TextMessage, chatCmd); err != nil {
		t.Fatalf("c2 write chat: %v", err)
	}
	_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
	var chatRecv wsEnvelope
	if err := c1.ReadJSON(&chatRecv); err != nil {
		t.Fatalf("c1 read chat: %v", err)
	}
	if chatRecv.Type != "chat" || chatRecv.Sender != "Bob" || chatRecv.Text != "这段太燃了" {
		t.Fatalf("unexpected chat broadcast: %+v", chatRecv)
	}
}
