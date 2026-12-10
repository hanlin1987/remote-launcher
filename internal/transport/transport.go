package transport

import (
	"context"
	"fmt"

	"github.com/local/remote-launcher/internal/model"
)

type Handler func(model.Command) *model.StateEvent

type StatusFunc func(string)

type Transport interface {
	Start(ctx context.Context, hostID string, handler Handler, onStatus StatusFunc) error
	PublishState(model.StateEvent) error
	PublishStatus(string) error
	Close() error
}

func Topics(hostID string) (cmd, state, status string) {
	prefix := fmt.Sprintf("rl/%s", hostID)
	return prefix + "/cmd", prefix + "/state", prefix + "/status"
}
