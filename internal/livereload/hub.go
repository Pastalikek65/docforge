package livereload

import (
	"context"
	"net/http"
	"sync/atomic"

	"github.com/gorilla/websocket"
)

var reloadMessage = []byte(`{"type":"reload"}`)

const sendBuffer = 8

type client struct {
	conn *websocket.Conn
	send chan []byte
}

func (c *client) writePump() {
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}

func (c *client) readPump(unregister chan<- *client) {
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
	_ = c.conn.Close()
	select {
	case unregister <- c:
	default:
	}
}

type Hub struct {
	register   chan *client
	unregister chan *client
	broadcast  chan []byte
	count      atomic.Int64
	upgrader   websocket.Upgrader
}

func NewHub() *Hub {
	return &Hub{
		register:   make(chan *client),
		unregister: make(chan *client),
		broadcast:  make(chan []byte, 256),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
}

// Run drives the hub until ctx is done.
func (h *Hub) Run(ctx context.Context) {
	clients := make(map[*client]struct{})
	for {
		select {
		case <-ctx.Done():
			for c := range clients {
				close(c.send)
				_ = c.conn.Close()
			}
			return
		case c := <-h.register:
			clients[c] = struct{}{}
			h.count.Add(1)
		case c := <-h.unregister:
			if _, ok := clients[c]; ok {
				delete(clients, c)
				close(c.send)
				h.count.Add(-1)
			}
		case msg := <-h.broadcast:
			for c := range clients {
				select {
				case c.send <- msg:
				default:
					// slow client: drop message rather than block everyone
				}
			}
		}
	}
}

func (h *Hub) Upgrade(w http.ResponseWriter, r *http.Request) error {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	c := &client{conn: conn, send: make(chan []byte, sendBuffer)}
	h.register <- c
	go c.writePump()
	go c.readPump(h.unregister)
	return nil
}

// Reload broadcasts a reload message to every connected client. It never
// blocks when no hub loop is consuming.
func (h *Hub) Reload() {
	select {
	case h.broadcast <- reloadMessage:
	default:
	}
}

func (h *Hub) ClientCount() int {
	return int(h.count.Load())
}
