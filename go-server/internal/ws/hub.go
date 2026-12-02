package ws

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type Incoming struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type Client struct {
	conn     *websocket.Conn
	send     chan []byte
	done     chan struct{}
	once     sync.Once
	hub      *Hub
	mu       sync.RWMutex
	userID   int64
	username string
	token    string
}

func (c *Client) UserID() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.userID
}

func (c *Client) Username() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.username
}

func (c *Client) SetUser(id int64, username string) {
	c.mu.Lock()
	c.userID = id
	c.username = username
	c.mu.Unlock()
}

func (c *Client) SetToken(token string) {
	c.mu.Lock()
	c.token = token
	c.mu.Unlock()
}

func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *Client) enqueue(payload []byte) {
	select {
	case <-c.done:
		return
	case c.send <- payload:
	default:
	}
}

func (c *Client) close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.conn.Close()
	})
}

type Hub struct {
	mu         sync.RWMutex
	clients    map[*Client]struct{}
	users      map[int64]map[*Client]struct{}
	register   chan *Client
	unregister chan *Client
	OnAuth     func(*Client, string)
	OnCashout  func(*Client, int64)
	OnRequest  func(*Client)
	Upgrader   websocket.Upgrader
}

func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]struct{}),
		users:      make(map[int64]map[*Client]struct{}),
		register:   make(chan *Client, 64),
		unregister: make(chan *Client, 64),
		Upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = struct{}{}
			h.mu.Unlock()
		case client := <-h.unregister:
			h.mu.Lock()
			delete(h.clients, client)
			if id := client.UserID(); id > 0 {
				if clients, ok := h.users[id]; ok {
					delete(clients, client)
					if len(clients) == 0 {
						delete(h.users, id)
					}
				}
			}
			h.mu.Unlock()
			client.close()
		}
	}
}

func encode(event string, data any) []byte {
	payload, err := json.Marshal(struct {
		Event string `json:"event"`
		Data  any    `json:"data"`
	}{event, data})
	if err != nil {
		return []byte(`{"event":"game:error","data":"encoding error"}`)
	}
	return payload
}

func (h *Hub) Send(client *Client, event string, data any) {
	client.enqueue(encode(event, data))
}

func (h *Hub) Broadcast(event string, data any) {
	payload := encode(event, data)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for client := range h.clients {
		client.enqueue(payload)
	}
}

func (h *Hub) SendToUser(userID int64, event string, data any) {
	payload := encode(event, data)
	h.mu.RLock()
	defer h.mu.RUnlock()
	if clients, ok := h.users[userID]; ok {
		for client := range clients {
			client.enqueue(payload)
		}
	}
}

func (h *Hub) Join(userID int64, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.users[userID] == nil {
		h.users[userID] = make(map[*Client]struct{})
	}
	h.users[userID][client] = struct{}{}
}

func (h *Hub) writePump(client *Client) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-client.done:
			return
		case payload := <-client.send:
			_ = client.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				h.unregister <- client
				return
			}
		case <-ticker.C:
			_ = client.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				h.unregister <- client
				return
			}
		}
	}
}

func (h *Hub) readPump(client *Client) {
	defer func() { h.unregister <- client }()
	_ = client.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	client.conn.SetPongHandler(func(string) error {
		return client.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})
	for {
		_, message, err := client.conn.ReadMessage()
		if err != nil {
			return
		}
		var incoming Incoming
		if err := json.Unmarshal(message, &incoming); err != nil {
			continue
		}
		switch incoming.Event {
		case "auth":
			var token string
			if json.Unmarshal(incoming.Data, &token) == nil && h.OnAuth != nil {
				h.OnAuth(client, token)
			}
		case "game:cashout":
			var betID int64
			if json.Unmarshal(incoming.Data, &betID) == nil && h.OnCashout != nil {
				h.OnCashout(client, betID)
			}
		case "game:requeststate":
			if h.OnRequest != nil {
				h.OnRequest(client)
			}
		}
	}
}

func (h *Hub) Serve(c *gin.Context) {
	conn, err := h.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	client := &Client{
		conn: conn,
		send: make(chan []byte, 128),
		done: make(chan struct{}),
		hub:  h,
	}
	h.register <- client
	if cookie, err := c.Request.Cookie("ndege_token"); err == nil && cookie.Value != "" && h.OnAuth != nil {
		h.OnAuth(client, cookie.Value)
	}
	go h.writePump(client)
	h.readPump(client)
}
