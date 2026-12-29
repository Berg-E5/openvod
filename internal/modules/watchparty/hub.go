package watchparty

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const roomAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

type RoomSummary struct {
	Code         string    `json:"code"`
	EpisodeID    int64     `json:"episode_id"`
	VideoTitle   string    `json:"video_title"`
	EpisodeTitle string    `json:"episode_title"`
	HostName     string    `json:"host_name"`
	Playing      bool      `json:"playing"`
	CurrentTime  float64   `json:"current_time"`
	PlaybackRate float64   `json:"playback_rate"`
	MemberCount  int       `json:"member_count"`
	Members      []string  `json:"members"`
	CreatedAt    time.Time `json:"created_at"`
}

type client struct {
	conn     *websocket.Conn
	nickname string
	send     chan []byte
}

type Room struct {
	mu           sync.RWMutex
	Code         string
	EpisodeID    int64
	VideoTitle   string
	EpisodeTitle string
	HostName     string
	Playing      bool
	CurrentTime  float64
	PlaybackRate float64
	LastStateAt  time.Time
	CreatedAt    time.Time
	clients      map[*client]struct{}
}

type wsEnvelope struct {
	Type         string   `json:"type"` // state | sync | chat | members | system | pong
	Action       string   `json:"action,omitempty"`
	Playing      bool     `json:"playing,omitempty"`
	CurrentTime  float64  `json:"current_time,omitempty"`
	PlaybackRate float64  `json:"playback_rate,omitempty"`
	Sender       string   `json:"sender,omitempty"`
	Text         string   `json:"text,omitempty"`
	Host         string   `json:"host,omitempty"`
	Members      []string `json:"members,omitempty"`
	Timestamp    int64    `json:"timestamp,omitempty"`
}

type Hub struct {
	mu    sync.RWMutex
	rooms map[string]*Room
}

func NewHub() *Hub {
	return &Hub{
		rooms: make(map[string]*Room),
	}
}

func (h *Hub) CreateRoom(episodeID int64, videoTitle, episodeTitle, hostName string) RoomSummary {
	h.mu.Lock()
	defer h.mu.Unlock()

	code := randomCode(6)
	for _, exists := h.rooms[code]; exists; _, exists = h.rooms[code] {
		code = randomCode(6)
	}
	if strings.TrimSpace(hostName) == "" {
		hostName = "房主"
	}
	now := time.Now()
	room := &Room{
		Code:         code,
		EpisodeID:    episodeID,
		VideoTitle:   videoTitle,
		EpisodeTitle: episodeTitle,
		HostName:     hostName,
		Playing:      false,
		CurrentTime:  0,
		PlaybackRate: 1.0,
		LastStateAt:  now,
		CreatedAt:    now,
		clients:      make(map[*client]struct{}),
	}
	h.rooms[code] = room
	return room.Summary()
}

func (h *Hub) GetRoom(code string) (RoomSummary, bool) {
	h.mu.RLock()
	room, ok := h.rooms[strings.ToUpper(strings.TrimSpace(code))]
	h.mu.RUnlock()
	if !ok {
		return RoomSummary{}, false
	}
	return room.Summary(), true
}

func (r *Room) Summary() RoomSummary {
	r.mu.RLock()
	defer r.mu.RUnlock()
	members := make([]string, 0, len(r.clients))
	for c := range r.clients {
		members = append(members, c.nickname)
	}
	estTime := r.CurrentTime
	if r.Playing {
		estTime += time.Since(r.LastStateAt).Seconds() * r.PlaybackRate
	}
	return RoomSummary{
		Code:         r.Code,
		EpisodeID:    r.EpisodeID,
		VideoTitle:   r.VideoTitle,
		EpisodeTitle: r.EpisodeTitle,
		HostName:     r.HostName,
		Playing:      r.Playing,
		CurrentTime:  estTime,
		PlaybackRate: r.PlaybackRate,
		MemberCount:  len(members),
		Members:      members,
		CreatedAt:    r.CreatedAt,
	}
}

func (r *Room) broadcast(msg wsEnvelope, exclude *client) {
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for c := range r.clients {
		if c == exclude {
			continue
		}
		select {
		case c.send <- raw:
		default:
		}
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, code, nickname string) {
	h.mu.RLock()
	room, ok := h.rooms[strings.ToUpper(strings.TrimSpace(code))]
	h.mu.RUnlock()
	if !ok {
		http.Error(w, "watch party room not found", http.StatusNotFound)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	nick := strings.TrimSpace(nickname)
	if nick == "" {
		nick = "影迷-" + randomCode(3)
	}
	if len([]rune(nick)) > 24 {
		nick = string([]rune(nick)[:24])
	}

	cl := &client{
		conn:     conn,
		nickname: nick,
		send:     make(chan []byte, 32),
	}

	room.mu.Lock()
	room.clients[cl] = struct{}{}
	if len(room.clients) == 1 {
		room.HostName = nick
	}
	members := make([]string, 0, len(room.clients))
	for c := range room.clients {
		members = append(members, c.nickname)
	}
	estTime := room.CurrentTime
	if room.Playing {
		estTime += time.Since(room.LastStateAt).Seconds() * room.PlaybackRate
	}
	initState := wsEnvelope{
		Type:         "state",
		Playing:      room.Playing,
		CurrentTime:  estTime,
		PlaybackRate: room.PlaybackRate,
		Host:         room.HostName,
		Members:      members,
		Timestamp:    time.Now().UnixMilli(),
	}
	room.mu.Unlock()

	if raw, err := json.Marshal(initState); err == nil {
		cl.send <- raw
	}
	room.broadcast(wsEnvelope{
		Type:      "system",
		Text:      nick + " 加入了放映厅",
		Members:   members,
		Host:      room.HostName,
		Timestamp: time.Now().UnixMilli(),
	}, cl)

	// Writer goroutine
	go func() {
		defer conn.Close()
		for msg := range cl.send {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	// Reader loop
	defer func() {
		room.mu.Lock()
		delete(room.clients, cl)
		close(cl.send)
		members := make([]string, 0, len(room.clients))
		for c := range room.clients {
			members = append(members, c.nickname)
		}
		if room.HostName == nick && len(members) > 0 {
			room.HostName = members[0]
		}
		newHost := room.HostName
		room.mu.Unlock()

		room.broadcast(wsEnvelope{
			Type:      "system",
			Text:      nick + " 离开了放映厅",
			Members:   members,
			Host:      newHost,
			Timestamp: time.Now().UnixMilli(),
		}, nil)
	}()

	conn.SetReadLimit(4096)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var in wsEnvelope
		if err := json.Unmarshal(data, &in); err != nil {
			continue
		}
		switch in.Type {
		case "ping":
			if b, err := json.Marshal(wsEnvelope{Type: "pong", Timestamp: time.Now().UnixMilli()}); err == nil {
				select {
				case cl.send <- b:
				default:
				}
			}
		case "sync":
			room.mu.Lock()
			if in.PlaybackRate > 0 && in.PlaybackRate <= 3 {
				room.PlaybackRate = in.PlaybackRate
			}
			if in.CurrentTime >= 0 {
				room.CurrentTime = in.CurrentTime
			}
			switch in.Action {
			case "play":
				room.Playing = true
			case "pause":
				room.Playing = false
			}
			room.LastStateAt = time.Now()
			out := wsEnvelope{
				Type:         "sync",
				Action:       in.Action,
				Playing:      room.Playing,
				CurrentTime:  room.CurrentTime,
				PlaybackRate: room.PlaybackRate,
				Sender:       nick,
				Timestamp:    time.Now().UnixMilli(),
			}
			room.mu.Unlock()
			room.broadcast(out, cl)
		case "chat":
			txt := strings.TrimSpace(in.Text)
			if txt == "" {
				continue
			}
			if len([]rune(txt)) > 200 {
				txt = string([]rune(txt)[:200])
			}
			room.broadcast(wsEnvelope{
				Type:      "chat",
				Sender:    nick,
				Text:      txt,
				Timestamp: time.Now().UnixMilli(),
			}, nil)
		}
	}
}

func randomCode(n int) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(roomAlphabet)))
	for i := 0; i < n; i++ {
		v, _ := rand.Int(rand.Reader, max)
		b[i] = roomAlphabet[v.Int64()]
	}
	return string(b)
}
