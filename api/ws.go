package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"real-time-forum/db"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type wsMessage struct {
	Type     string `json:"type"` // reaction_update, post_created, presence, dm_message, typing
	PostID   int    `json:"postId,omitempty"`
	Likes    int    `json:"likes,omitempty"`
	Dislikes int    `json:"dislikes,omitempty"`
	UserID   int    `json:"userId,omitempty"` // Which user made the reaction
	Online   bool   `json:"online,omitempty"` // For presence updates
	// For post_created type
	Post interface{} `json:"post,omitempty"`

	// --- Direct messages ---
	ToUserID   int         `json:"toUserId,omitempty"`
	FromUserID int         `json:"fromUserId,omitempty"`
	FromNick   string      `json:"fromNick,omitempty"`
	DM         interface{} `json:"dm,omitempty"`

	// --- Typing indicator ---
	IsTyping bool `json:"isTyping,omitempty"`
}

var hub = newHub()

type wsClient struct {
	conn   *websocket.Conn
	userID int
	nick   string
}

type wsHub struct {
	clients    map[*websocket.Conn]wsClient // conn -> wsClient
	userCounts map[int]int                  // userID -> connection count
	addCh      chan wsClient
	remCh      chan *websocket.Conn
	pubCh      chan wsMessage
	mu         sync.RWMutex
}

func newHub() *wsHub {
	h := &wsHub{
		clients:    map[*websocket.Conn]wsClient{},
		userCounts: map[int]int{},
		addCh:      make(chan wsClient),
		remCh:      make(chan *websocket.Conn),
		pubCh:      make(chan wsMessage, 32),
	}
	go h.run()
	return h
}

func (h *wsHub) run() {
	for {
		select {
		case c := <-h.addCh:
			h.mu.Lock()
			h.clients[c.conn] = c
			prev := h.userCounts[c.userID]
			h.userCounts[c.userID] = prev + 1
			h.mu.Unlock()
			if prev == 0 {
				// First connection for this user: broadcast online
				h.pubCh <- wsMessage{Type: "presence", UserID: c.userID, Online: true}
			}
		case c := <-h.remCh:
			h.mu.Lock()
			cl, ok := h.clients[c]
			delete(h.clients, c)
			if ok {
				remaining := h.userCounts[cl.userID] - 1
				if remaining <= 0 {
					delete(h.userCounts, cl.userID)
					// Last connection closed: broadcast offline
					h.pubCh <- wsMessage{Type: "presence", UserID: cl.userID, Online: false}
				} else {
					h.userCounts[cl.userID] = remaining
				}
			}
			h.mu.Unlock()
			_ = c.Close()
		case msg := <-h.pubCh:
			h.mu.RLock()
			for c, cl := range h.clients {
				uid := cl.userID
				// DM messages are only for the receiver (and echo to sender)
				if msg.Type == "dm_message" {
					if msg.ToUserID != 0 {
						if uid != msg.ToUserID && uid != msg.FromUserID {
							continue
						}
					}
				}
				// Typing notifications go only to the receiver
				if msg.Type == "typing" {
					if msg.ToUserID != 0 {
						if uid != msg.ToUserID {
							continue
						}
					}
				}
				_ = c.WriteJSON(msg)
			}
			h.mu.RUnlock()
		}
	}
}

func (h *wsHub) add(c wsClient)           { h.addCh <- c }
func (h *wsHub) remove(c *websocket.Conn) { h.remCh <- c }
func publish(msg wsMessage)               { hub.pubCh <- msg }

// disconnectUser closes all active sockets for a user and triggers presence updates.
func (h *wsHub) disconnectUser(userID int) {
	if userID <= 0 {
		return
	}

	h.mu.RLock()
	var targets []*websocket.Conn
	for c, cl := range h.clients {
		if cl.userID == userID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range targets {
		h.remove(c)
	}
}

// liveUserOnline returns true if the user has an active WebSocket connection.
func liveUserOnline(userID int) bool {
	if userID <= 0 {
		return false
	}
	hub.mu.RLock()
	count, ok := hub.userCounts[userID]
	hub.mu.RUnlock()
	return ok && count > 0
}

type wsInbound struct {
	Type     string `json:"type"`
	ToUserID int    `json:"toUserId"`
	IsTyping bool   `json:"isTyping"`
}

func WS(w http.ResponseWriter, r *http.Request) {
	// Require valid session to connect
	userID, err := db.GetUserID(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	user, err := db.GetUserByID(userID)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("ws upgrade error:", err)
		return
	}
	// Small limit; we only accept tiny JSON payloads.
	c.SetReadLimit(8 * 1024)

	hub.add(wsClient{conn: c, userID: userID, nick: user.Nickname})
	defer hub.remove(c)

	for {
		_, data, err := c.ReadMessage()
		if err != nil {
			return
		}

		var in wsInbound
		if err := json.Unmarshal(data, &in); err != nil {
			continue
		}
		if in.Type != "typing" {
			continue
		}
		if in.ToUserID <= 0 || in.ToUserID == userID {
			continue
		}

		publish(wsMessage{
			Type:       "typing",
			ToUserID:   in.ToUserID,
			FromUserID: userID,
			FromNick:   user.Nickname,
			IsTyping:   in.IsTyping,
		})
	}
}
