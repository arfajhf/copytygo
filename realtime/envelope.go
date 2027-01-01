// Package realtime defines transport-neutral messages and a local broadcaster.
//
// The local broadcaster is not a WebSocket endpoint. Callers must authenticate
// clients and authorize channel subscriptions before exposing its messages.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	// DefaultQueueCapacity bounds pending messages per subscriber.
	DefaultQueueCapacity = 32

	// DefaultMaxPayloadBytes bounds encoded event data.
	DefaultMaxPayloadBytes = 64 * 1024

	// DefaultMaxSubscriptions bounds the number of active subscriptions.
	DefaultMaxSubscriptions = 1024

	// MaxNameBytes bounds channel and event identifiers.
	MaxNameBytes = 128
)

var (
	ErrInvalidChannel  = errors.New("realtime: invalid channel")
	ErrInvalidEvent    = errors.New("realtime: invalid event")
	ErrInvalidPayload  = errors.New("realtime: payload is not JSON-encodable")
	ErrPayloadTooLarge = errors.New("realtime: payload exceeds size limit")
	ErrClosed          = errors.New("realtime: broadcaster is closed")
	ErrLimitReached    = errors.New("realtime: subscription limit reached")
	ErrSlowConsumer    = errors.New("realtime: slow subscriber disconnected")
)

// Envelope is the stable JSON event shape shared by native and hosted adapters.
type Envelope struct {
	Channel string          `json:"channel"`
	Event   string          `json:"event"`
	Data    json.RawMessage `json:"data"`
}

// Broadcaster emits an event to a named channel. Delivery is best-effort;
// successful return does not prove a remote client received the event.
type Broadcaster interface {
	Broadcast(ctx context.Context, channel, event string, payload any) error
}

// NewEnvelope validates channel and event identifiers, encodes the payload,
// and enforces a maximum encoded payload length.
func NewEnvelope(channel, event string, payload any, maxPayloadBytes int) (Envelope, error) {
	if !validName(channel) {
		return Envelope{}, fmt.Errorf("%w: use 1-%d ASCII letters, digits, _, -, . or :", ErrInvalidChannel, MaxNameBytes)
	}
	if !validName(event) {
		return Envelope{}, fmt.Errorf("%w: use 1-%d ASCII letters, digits, _, -, . or :", ErrInvalidEvent, MaxNameBytes)
	}
	if maxPayloadBytes <= 0 {
		return Envelope{}, fmt.Errorf("realtime: maximum payload must be positive")
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if len(encoded) > maxPayloadBytes {
		return Envelope{}, fmt.Errorf("%w: %d bytes (maximum %d)", ErrPayloadTooLarge, len(encoded), maxPayloadBytes)
	}
	return Envelope{Channel: channel, Event: event, Data: encoded}, nil
}

// validName disallows control characters, whitespace, URLs and path separators.
// The first character cannot be punctuation other than underscore.
func validName(name string) bool {
	if len(name) == 0 || len(name) > MaxNameBytes {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		alpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		digit := ch >= '0' && ch <= '9'
		if alpha || digit || ch == '_' {
			continue
		}
		if i > 0 && (ch == '-' || ch == '.' || ch == ':') {
			continue
		}
		return false
	}
	return true
}
