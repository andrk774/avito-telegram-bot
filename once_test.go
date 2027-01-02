package main

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestOnceRequiresTopicsAndHonorsCancellation(t *testing.T) {
	st := openStore(filepath.Join(t.TempDir(), "state.json"))
	if checkOnce(context.Background(), st) == nil {
		t.Fatal("missing topics accepted")
	}
	st.Topics = make([]Topic, 31)
	if checkOnce(context.Background(), st) == nil {
		t.Fatal("excessive topics accepted")
	}
	st.Topics = []Topic{{ID: "one", URL: "https://www.avito.ru/rossiya"}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if checkOnce(ctx, st) != context.Canceled {
		t.Fatal("cancelled run must not request source")
	}
}

func TestOnceCancellationDuringLastFetchKeepsPending(t *testing.T) {
	oldTG, oldHTTP := telegramClient, httpClient
	defer func() { telegramClient, httpClient = oldTG, oldHTTP }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	path := filepath.Join(t.TempDir(), "state.json")
	st := openStore(path)
	st.addTopic(Topic{ID: "one", URL: "https://www.avito.ru/"})
	st.setSetting("chat_id", "123")
	st.Pending = []pendingNotification{{TopicID: "one", Text: "retry later"}}
	st.flush()
	calls := 0
	telegramClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		calls++
		// Initial delivery fails. A final attempt after cancellation would lose this item.
		if calls == 1 {
			return response(`{"ok":false}`), nil
		}
		return response(`{"ok":true}`), nil
	})}
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		cancel()
		return nil, ctx.Err()
	})}
	if err := checkOnce(ctx, st); err != context.Canceled {
		t.Errorf("got %v, want cancellation", err)
	}
	if calls != 1 || len(openStore(path).Pending) != 1 {
		t.Fatalf("calls=%d, pending=%d", calls, len(st.Pending))
	}
}

func TestOnceCancellationReachesInFlightDelivery(t *testing.T) {
	oldTG, oldHTTP := telegramClient, httpClient
	defer func() { telegramClient, httpClient = oldTG, oldHTTP }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	path := filepath.Join(t.TempDir(), "state.json")
	st := openStore(path)
	st.addTopic(Topic{ID: "one", URL: "https://www.avito.ru/"})
	st.setSetting("chat_id", "123")
	st.Pending = []pendingNotification{{Text: "one"}, {Text: "two"}}
	st.flush()
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected source request")
		return nil, context.Canceled
	})}
	calls := 0
	telegramClient = &http.Client{Transport: mockTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		cancel()
		select {
		case <-req.Context().Done():
		case <-time.After(time.Second):
			t.Error("request did not inherit watcher cancellation")
		}
		return nil, context.Canceled
	})}
	if err := checkOnce(ctx, st); err != context.Canceled {
		t.Errorf("got %v, want cancellation", err)
	}
	if calls != 1 || len(openStore(path).Pending) != 2 {
		t.Fatalf("calls=%d, pending=%d", calls, len(st.Pending))
	}
}
