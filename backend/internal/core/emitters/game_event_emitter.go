package emitters

import "context"

type GameEventEmitter interface {
	EmitRoundStarted(ctx context.Context, event RoundStartedEvent) error
}
