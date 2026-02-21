package redis

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mvcris/maya-guessr/backend/internal/core/emitters"
	"github.com/redis/go-redis/v9"
)

const (
	EventTypeRoundStarted = "round_started"

	gameEventsChannel = "game_events:%s"
)

type GameEventEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type RedisGameEventEmitter struct {
	client *redis.Client
}

func NewRedisGameEventEmitter(client *redis.Client) emitters.GameEventEmitter {
	return &RedisGameEventEmitter{client: client}
}

func (e *RedisGameEventEmitter) EmitRoundStarted(ctx context.Context, event emitters.RoundStartedEvent) error {
	return e.publish(ctx, event.GameID, EventTypeRoundStarted, event)
}

func (e *RedisGameEventEmitter) publish(ctx context.Context, gameID string, eventType string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal event payload: %w", err)
	}

	envelope := GameEventEnvelope{
		Type:    eventType,
		Payload: data,
	}

	envelopeData, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("failed to marshal event envelope: %w", err)
	}

	channel := fmt.Sprintf(gameEventsChannel, gameID)
	return e.client.Publish(ctx, channel, string(envelopeData)).Err()
}
