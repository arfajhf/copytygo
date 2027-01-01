package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestEnvelopeValidatesIdentifiersAndSize(t *testing.T) {
	for _, channel := range []string{"", " leading", "channel/name", "foo bar", ".hidden", strings.Repeat("x", MaxNameBytes+1), "emoji🔥"} {
		_, err := NewEnvelope(channel, "updated", 1, 200)
		if !errors.Is(err, ErrInvalidChannel) {
			t.Errorf("channel %q: expected ErrInvalidChannel, got %v", channel, err)
		}
	}
	for _, event := range []string{"", "bad event", "/updates", strings.Repeat("a", MaxNameBytes+1)} {
		_, err := NewEnvelope("public:news", event, 1, 200)
		if !errors.Is(err, ErrInvalidEvent) {
			t.Errorf("event %q: expected ErrInvalidEvent, got %v", event, err)
		}
	}
	msg, err := NewEnvelope("private-user_1", "notification.created", map[string]string{"text": "ok"}, 200)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Channel != "private-user_1" || msg.Event != "notification.created" {
		t.Fatalf("unexpected envelope: %+v", msg)
	}
	var decoded map[string]string
	if err := json.Unmarshal(msg.Data, &decoded); err != nil || decoded["text"] != "ok" {
		t.Fatalf("unexpected encoded payload: %s, %v", msg.Data, err)
	}
	if _, err := NewEnvelope("news", "created", strings.Repeat("x", 200), 100); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected size limit, got %v", err)
	}
	if _, err := NewEnvelope("news", "created", make(chan int), 100); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected invalid payload, got %v", err)
	}
	if _, err := NewEnvelope("news", "created", true, 0); err == nil {
		t.Fatal("expected nonpositive size rejection")
	}
}

func TestLocalBroadcastIsolationAndUnsubscribe(t *testing.T) {
	b, err := NewLocal(Options{QueueCapacity: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	a, stopA, err := b.Subscribe("public.news")
	if err != nil {
		t.Fatal(err)
	}
	c, stopC, err := b.Subscribe("public.news")
	if err != nil {
		t.Fatal(err)
	}
	private, stopPrivate, err := b.Subscribe("private.user")
	if err != nil {
		t.Fatal(err)
	}
	defer stopA()
	defer stopC()
	defer stopPrivate()
	if err := b.Broadcast(context.Background(), "public.news", "created", map[string]int{"id": 5}); err != nil {
		t.Fatal(err)
	}
	first := <-a
	second := <-c
	first.Data[0] = 'X'
	if string(second.Data) != `{"id":5}` {
		t.Fatalf("subscriber buffers were shared: %s", second.Data)
	}
	select {
	case <-private:
		t.Fatal("unrelated channel received event")
	default:
	}
	stopA()
	stopA()
	if chCount, subs := b.Stats(); chCount != 2 || subs != 2 {
		t.Fatalf("unexpected counts after unsubscribe: %d channels, %d subscribers", chCount, subs)
	}
	if _, open := <-a; open {
		t.Fatal("unsubscribed channel remains open")
	}
	if err := b.Broadcast(context.Background(), "public.news", "updated", 7); err != nil {
		t.Fatal(err)
	}
	if got := <-c; string(got.Data) != "7" {
		t.Fatalf("unexpected data: %s", got.Data)
	}
}

func TestLocalSlowConsumerIsDisconnected(t *testing.T) {
	b, err := NewLocal(Options{QueueCapacity: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	slow, stopSlow, _ := b.Subscribe("updates")
	fast, stopFast, _ := b.Subscribe("updates")
	defer stopSlow()
	defer stopFast()
	if err := b.Broadcast(context.Background(), "updates", "one", 1); err != nil {
		t.Fatal(err)
	}
	<-fast
	if err := b.Broadcast(context.Background(), "updates", "two", 2); !errors.Is(err, ErrSlowConsumer) {
		t.Fatalf("expected ErrSlowConsumer, got %v", err)
	}
	<-fast
	if _, open := <-slow; !open { // previously queued event is still readable
		t.Fatal("slow subscriber lost a queued event")
	}
	if _, open := <-slow; open {
		t.Fatal("slow subscriber should be disconnected")
	}
	if channels, subs := b.Stats(); channels != 1 || subs != 1 {
		t.Fatalf("unexpected counts after eviction: %d, %d", channels, subs)
	}
}

func TestLocalLimitsCancellationAndClose(t *testing.T) {
	for _, opts := range []Options{{QueueCapacity: -1}, {MaxPayloadBytes: -1}, {MaxSubscriptions: -1}} {
		if _, err := NewLocal(opts); err == nil {
			t.Fatalf("expected invalid options rejection: %+v", opts)
		}
	}
	b, err := NewLocal(Options{QueueCapacity: 1, MaxPayloadBytes: 10, MaxSubscriptions: 1})
	if err != nil {
		t.Fatal(err)
	}
	only, unsubscribe, err := b.Subscribe("news")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Subscribe("other"); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("expected subscription limit, got %v", err)
	}
	if _, _, err := b.Subscribe("../news"); !errors.Is(err, ErrInvalidChannel) {
		t.Fatalf("expected invalid channel, got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := b.Broadcast(ctx, "news", "event", 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if err := b.Broadcast(context.Background(), "news", "event", strings.Repeat("a", 12)); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected payload limit, got %v", err)
	}
	select {
	case <-only:
		t.Fatal("failed or canceled broadcasts should not deliver")
	default:
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	unsubscribe()
	if _, open := <-only; open {
		t.Fatal("close must terminate all streams")
	}
	if _, _, err := b.Subscribe("news"); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected closed, got %v", err)
	}
	if err := b.Broadcast(context.Background(), "news", "event", true); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected closed, got %v", err)
	}
	if channels, subs := b.Stats(); channels != 0 || subs != 0 {
		t.Fatalf("nonzero stats after close: %d, %d", channels, subs)
	}
}

func TestLocalConcurrentBroadcastSubscribeAndShutdown(t *testing.T) {
	b, err := NewLocal(Options{QueueCapacity: 1024, MaxSubscriptions: 256})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch, unsubscribe, err := b.Subscribe("public:updates")
			if err != nil {
				if errors.Is(err, ErrClosed) {
					return
				}
				t.Errorf("Subscribe: %v", err)
				return
			}
			defer unsubscribe()
			for {
				select {
				case _, open := <-ch:
					if !open {
						return
					}
				default:
					return
				}
			}
		}()
	}
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 12; n++ {
				err := b.Broadcast(context.Background(), "public:updates", "test", n)
				if err != nil && !errors.Is(err, ErrClosed) && !errors.Is(err, ErrSlowConsumer) {
					t.Errorf("Broadcast: %v", err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = b.Close()
	}()
	wg.Wait()
	if channels, subs := b.Stats(); channels != 0 || subs != 0 {
		t.Fatalf("leaked subscriptions: %d channels, %d subscribers", channels, subs)
	}
}
