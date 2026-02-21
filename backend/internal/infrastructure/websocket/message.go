package websocket

import "encoding/json"

const (
	MessageTypeJoinRoom    = "join_room"
	MessageTypeLeaveRoom   = "leave_room"
	MessageTypeRoomMessage = "room_message"
	MessageTypeError       = "error"
)

type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type JoinRoomPayload struct {
	RoomID string `json:"room_id"`
}

type LeaveRoomPayload struct {
	RoomID string `json:"room_id"`
}

type RoomMessagePayload struct {
	RoomID  string          `json:"room_id"`
	Content json.RawMessage `json:"content"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}

type RoomBroadcast struct {
	RoomID  string `json:"room_id"`
	UserID  string `json:"user_id"`
	Message []byte `json:"message"`
}
