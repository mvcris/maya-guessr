package websocket

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 4096
)

type Client struct {
	Hub       *Hub
	UserID    string
	Conn      *websocket.Conn
	Send      chan []byte
	closeOnce sync.Once
}

func NewClient(hub *Hub, userID string, conn *websocket.Conn) *Client {
	return &Client{
		Hub:    hub,
		UserID: userID,
		Conn:   conn,
		Send:   make(chan []byte, 256),
	}
}

func (c *Client) ReadPump() {
	defer func() {
		c.closeOnce.Do(func() {
			c.Hub.unregister <- c
			c.Conn.Close()
		})
	}()

	c.Conn.SetReadLimit(maxMessageSize)
	c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, rawMsg, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("websocket read error: %v", err)
			}
			break
		}

		var msg Message
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			c.sendError("invalid message format")
			continue
		}

		c.handleMessage(msg)
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.closeOnce.Do(func() {
			c.Hub.unregister <- c
			c.Conn.Close()
		})
	}()

	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) handleMessage(msg Message) {
	switch msg.Type {
	case MessageTypeJoinRoom:
		var payload JoinRoomPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			c.sendError("invalid join_room payload")
			return
		}
		c.Hub.JoinRoom(c, payload.RoomID)

	case MessageTypeLeaveRoom:
		var payload LeaveRoomPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			c.sendError("invalid leave_room payload")
			return
		}
		c.Hub.LeaveRoom(c, payload.RoomID)

	case MessageTypeRoomMessage:
		var payload RoomMessagePayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			c.sendError("invalid room_message payload")
			return
		}
		broadcast := RoomBroadcast{
			RoomID:  payload.RoomID,
			UserID:  c.UserID,
			Message: msg.Payload,
		}
		data, err := json.Marshal(broadcast)
		if err != nil {
			log.Printf("websocket room broadcast marshal error: %v", err)
			return
		}
		c.Hub.broadcast <- data

	default:
		c.sendError("unknown message type: " + msg.Type)
	}
}

func (c *Client) sendError(message string) {
	payload, _ := json.Marshal(ErrorPayload{Message: message})
	msg, _ := json.Marshal(Message{
		Type:    MessageTypeError,
		Payload: payload,
	})
	select {
	case c.Send <- msg:
	default:
	}
}
