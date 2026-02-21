package websocket

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	localredis "github.com/mvcris/maya-guessr/backend/internal/infrastructure/redis"
)

const (
	redisChannelPrefix     = "ws:room:"
	gameEventsChannelPrefix = "game_events:"
)

type Hub struct {
	clients       map[*Client]bool
	rooms         map[string]map[*Client]bool
	roomContexts  map[string]context.CancelFunc // per-room context for Redis subscriptions
	register      chan *Client
	unregister    chan *Client
	broadcast     chan []byte
	pubsub        *localredis.PubSub
	mu            sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
}

func NewHub(pubsub *localredis.PubSub) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{
		clients:      make(map[*Client]bool),
		rooms:        make(map[string]map[*Client]bool),
		roomContexts: make(map[string]context.CancelFunc),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		broadcast:    make(chan []byte, 256),
		pubsub:       pubsub,
		ctx:          ctx,
		cancel:       cancel,
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()
			log.Printf("ws: client connected (user=%s)", client.UserID)

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				toUnsubscribe := h.removeClientFromAllRoomsLocked(client)
				delete(h.clients, client)
				h.mu.Unlock()
				for _, roomID := range toUnsubscribe {
					h.unsubscribeFromRoom(roomID)
				}
				close(client.Send)
				log.Printf("ws: client disconnected (user=%s)", client.UserID)
			} else {
				h.mu.Unlock()
			}

		case data := <-h.broadcast:
			var rb RoomBroadcast
			if err := json.Unmarshal(data, &rb); err != nil {
				log.Printf("ws: invalid broadcast data: %v", err)
				continue
			}
			h.pubsub.Publish(h.ctx, redisChannelPrefix+rb.RoomID, string(data))

		case <-h.ctx.Done():
			return
		}
	}
}

func (h *Hub) RegisterClient(client *Client) {
	h.register <- client
}

func (h *Hub) JoinRoom(client *Client, roomID string) {
	h.mu.Lock()
	needSubscribe := false
	var roomCtx context.Context
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]bool)
		var cancel context.CancelFunc
		roomCtx, cancel = context.WithCancel(h.ctx)
		h.roomContexts[roomID] = cancel
		needSubscribe = true
	}
	h.rooms[roomID][client] = true
	h.mu.Unlock()

	if needSubscribe {
		// Double-check the room still exists before subscribing
		h.mu.RLock()
		_, stillExists := h.rooms[roomID]
		h.mu.RUnlock()
		if !stillExists {
			return
		}
		h.subscribeToRoom(roomID, roomCtx)
	}
	log.Printf("ws: user %s joined room %s", client.UserID, roomID)
}

func (h *Hub) LeaveRoom(client *Client, roomID string) {
	h.mu.Lock()
	var shouldUnsubscribe bool
	if clients, ok := h.rooms[roomID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.rooms, roomID)
			shouldUnsubscribe = true
		}
	}
	h.mu.Unlock()

	if shouldUnsubscribe {
		h.unsubscribeFromRoom(roomID)
	}
	log.Printf("ws: user %s left room %s", client.UserID, roomID)
}

func (h *Hub) subscribeToRoom(roomID string, roomCtx context.Context) {
	// Subscribe to direct room messages (client-to-client via WebSocket)
	roomChannel := redisChannelPrefix + roomID
	h.pubsub.SubscribeCallback(roomCtx, roomChannel, func(payload string) {
		var rb RoomBroadcast
		if err := json.Unmarshal([]byte(payload), &rb); err != nil {
			log.Printf("ws: invalid redis message on %s: %v", roomChannel, err)
			return
		}
		h.deliverToRoom(rb.RoomID, rb.Message)
	})

	// Subscribe to game events (emitted by use cases via GameEventEmitter)
	gameChannel := gameEventsChannelPrefix + roomID
	h.pubsub.SubscribeCallback(roomCtx, gameChannel, func(payload string) {
		h.deliverToRoom(roomID, []byte(payload))
	})
}

func (h *Hub) deliverToRoom(roomID string, message []byte) {
	h.mu.RLock()
	clients, ok := h.rooms[roomID]
	if !ok {
		h.mu.RUnlock()
		return
	}
	// Copy client list to avoid holding lock during send
	targets := make([]*Client, 0, len(clients))
	for client := range clients {
		targets = append(targets, client)
	}
	h.mu.RUnlock()

	for _, client := range targets {
		select {
		case client.Send <- message:
		default:
			// Client buffer full, skip
		}
	}
}

// removeClientFromAllRoomsLocked removes client from all rooms. Caller must hold h.mu.
// Returns room IDs that should be unsubscribed (now empty).
func (h *Hub) removeClientFromAllRoomsLocked(client *Client) []string {
	var toUnsubscribe []string
	for roomID, clients := range h.rooms {
		if _, ok := clients[client]; ok {
			delete(clients, client)
			if len(clients) == 0 {
				delete(h.rooms, roomID)
				toUnsubscribe = append(toUnsubscribe, roomID)
			}
		}
	}
	return toUnsubscribe
}

func (h *Hub) removeClientFromAllRooms(client *Client) {
	h.mu.Lock()
	toUnsubscribe := h.removeClientFromAllRoomsLocked(client)
	h.mu.Unlock()

	for _, roomID := range toUnsubscribe {
		h.unsubscribeFromRoom(roomID)
	}
}

// unsubscribeFromRoom cancels the room's Redis subscription context. Must not be called while holding h.mu.
func (h *Hub) unsubscribeFromRoom(roomID string) {
	h.mu.Lock()
	cancel, ok := h.roomContexts[roomID]
	if ok {
		delete(h.roomContexts, roomID)
	}
	h.mu.Unlock()

	if ok && cancel != nil {
		cancel()
	}
}

func (h *Hub) Stop() {
	h.cancel()
}
