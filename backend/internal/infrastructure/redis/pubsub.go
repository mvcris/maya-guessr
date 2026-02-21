package redis

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"
)

type PubSub struct {
	client *redis.Client
}

func NewPubSub(client *redis.Client) *PubSub {
	return &PubSub{client: client}
}

func (ps *PubSub) Publish(ctx context.Context, channel string, message string) error {
	return ps.client.Publish(ctx, channel, message).Err()
}

func (ps *PubSub) Subscribe(ctx context.Context, channel string) <-chan string {
	sub := ps.client.Subscribe(ctx, channel)
	ch := make(chan string, 256)

	go func() {
		defer close(ch)
		defer sub.Close()

		msgCh := sub.Channel()
		for {
			select {
			case msg, ok := <-msgCh:
				if !ok {
					return
				}
				ch <- msg.Payload
			case <-ctx.Done():
				return
			}
		}
	}()

	return ch
}

func (ps *PubSub) SubscribeCallback(ctx context.Context, channel string, callback func(payload string)) {
	sub := ps.client.Subscribe(ctx, channel)

	go func() {
		defer func() {
			if err := sub.Close(); err != nil {
				log.Printf("redis pubsub: error closing subscription for channel %s: %v", channel, err)
			}
		}()

		msgCh := sub.Channel()
		for {
			select {
			case msg, ok := <-msgCh:
				if !ok {
					return
				}
				callback(msg.Payload)
			case <-ctx.Done():
				log.Printf("redis pubsub: unsubscribed from channel %s", channel)
				return
			}
		}
	}()
}
