package realtime

import (
	"context"
	"fmt"
	"sync"
)

// Options configures resource bounds for the in-process broadcaster.
type Options struct {
	QueueCapacity    int
	MaxPayloadBytes  int
	MaxSubscriptions int
}

// Local broadcasts messages to channels within one Go process.
//
// It makes no delivery or persistence guarantees, and does not authorize
// subscribers. The HTTP/WebSocket layer must check identity and permissions.
type Local struct {
	mu               sync.Mutex
	subscribers      map[string]map[uint64]chan Envelope
	nextID           uint64
	active           int
	closed           bool
	queueCapacity    int
	maxPayloadBytes  int
	maxSubscriptions int
}

// NewLocal creates a bounded, inactive-until-used broadcaster.
// A zero-valued option uses the safe default; negative values are invalid.
func NewLocal(options Options) (*Local, error) {
	if options.QueueCapacity < 0 || options.MaxPayloadBytes < 0 || options.MaxSubscriptions < 0 {
		return nil, fmt.Errorf("realtime: options cannot be negative")
	}
	if options.QueueCapacity == 0 {
		options.QueueCapacity = DefaultQueueCapacity
	}
	if options.MaxPayloadBytes == 0 {
		options.MaxPayloadBytes = DefaultMaxPayloadBytes
	}
	if options.MaxSubscriptions == 0 {
		options.MaxSubscriptions = DefaultMaxSubscriptions
	}
	return &Local{
		subscribers:      make(map[string]map[uint64]chan Envelope),
		queueCapacity:    options.QueueCapacity,
		maxPayloadBytes:  options.MaxPayloadBytes,
		maxSubscriptions: options.MaxSubscriptions,
	}, nil
}

// Subscribe returns a bounded stream for an authorized caller.
//
// The caller MUST first enforce access to channel, including for private-
// and presence- channels. Call unsubscribe on disconnect. It is safe to call
// unsubscribe repeatedly or after Close; it never closes another subscriber.
func (b *Local) Subscribe(channel string) (<-chan Envelope, func(), error) {
	if !validName(channel) {
		return nil, nil, ErrInvalidChannel
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, ErrClosed
	}
	if b.active >= b.maxSubscriptions {
		return nil, nil, ErrLimitReached
	}

	b.nextID++
	id := b.nextID
	pending := make(chan Envelope, b.queueCapacity)
	if b.subscribers[channel] == nil {
		b.subscribers[channel] = make(map[uint64]chan Envelope)
	}
	b.subscribers[channel][id] = pending
	b.active++

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.removeLocked(channel, id)
		})
	}
	return pending, unsubscribe, nil
}

// Broadcast queues a JSON event for all current local subscribers.
//
// A slow subscriber is disconnected rather than allowing unbounded buffering.
// If any subscriber was disconnected, Broadcast returns ErrSlowConsumer even
// though delivery to other subscribers may have succeeded. Caller cancellation
// prevents delivery if the context was already canceled.
func (b *Local) Broadcast(ctx context.Context, channel, event string, payload any) error {
	if ctx == nil {
		return fmt.Errorf("realtime: context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	msg, err := NewEnvelope(channel, event, payload, b.maxPayloadBytes)
	if err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return ErrClosed
	}
	slow := 0
	for id, pending := range b.subscribers[channel] {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Give each subscriber a distinct buffer: json.RawMessage is mutable.
		copyOfMessage := msg
		copyOfMessage.Data = append([]byte(nil), msg.Data...)
		select {
		case pending <- copyOfMessage:
		default:
			b.removeLocked(channel, id)
			slow++
		}
	}
	if slow > 0 {
		return fmt.Errorf("%w: %d subscriber(s)", ErrSlowConsumer, slow)
	}
	return nil
}

// Stats returns counts only; it never exposes private channel names.
func (b *Local) Stats() (channels, subscriptions int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subscribers), b.active
}

// Close disconnects every subscriber and prevents new subscriptions/messages.
// It is idempotent and safe while Broadcast or unsubscribe are running.
func (b *Local) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	for channel, entries := range b.subscribers {
		for id := range entries {
			b.removeLocked(channel, id)
		}
	}
	return nil
}

func (b *Local) removeLocked(channel string, id uint64) {
	entries := b.subscribers[channel]
	if entries == nil {
		return
	}
	pending, ok := entries[id]
	if !ok {
		return
	}
	delete(entries, id)
	b.active--
	close(pending)
	if len(entries) == 0 {
		delete(b.subscribers, channel)
	}
}
