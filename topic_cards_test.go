package main

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestMutedTopicScanPersistsWithoutNotifications(t *testing.T) {
	oldTG, oldHTTP, oldOwner := telegramClient, httpClient, ownerChatID
	defer func() { telegramClient = oldTG; httpClient = oldHTTP; ownerChatID = oldOwner }()
	ownerChatID = "123"
	telegramClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("muted scan sent a notification")
		return nil, nil
	})}
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		return response(`<div data-marker="item" data-item-id="123"><a href="/phone_123" data-marker="item-title">Phone</a><meta itemprop="price" content="100"></div>`), nil
	})}
	file := filepath.Join(t.TempDir(), "state.json")
	st := openStore(file)
	topic := Topic{ID: "test", Name: "<phone>", URL: "https://www.avito.ru/", MinPrice: 50, MaxPrice: 200, Include: []string{"<script>"}}
	st.addTopic(topic)
	st.setSetting("chat_id", "123")
	handleCallback(context.Background(), st, "mute:test", "other", "id")
	if st.topics()[0].Muted {
		t.Fatal("unauthorized mute")
	}
	st.setTopicMuted("test", true)
	if err := scanTopic(context.Background(), st, topic); err != nil {
		t.Fatal(err)
	}
	st = openStore(file)
	current := st.topics()[0]
	if !current.Muted || current.LastChecked == "" || current.LastResult != "Успешно" || st.priceCount("test") != 1 {
		t.Fatalf("state not persisted: %+v", current)
	}
	card := topicCard(current)
	if strings.Contains(card, "<phone>") || !strings.Contains(card, "&lt;script&gt;") || !strings.Contains(card, "Цена от 50") {
		t.Fatal(card)
	}
}

func TestMutedPendingDoesNotBlockOtherTopicAndSurvivesRestart(t *testing.T) {
	old := telegramClient
	defer func() { telegramClient = old }()
	calls := 0
	telegramClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) { calls++; return response(`{"ok":true}`), nil })}
	file := filepath.Join(t.TempDir(), "state.json")
	st := openStore(file)
	st.addTopic(Topic{ID: "muted", Muted: true})
	st.addTopic(Topic{ID: "live"})
	st.setSetting("chat_id", "123")
	st.Pending = []pendingNotification{{TopicID: "muted", Text: "held"}, {TopicID: "live", Text: "deliver"}}
	st.flush()
	st.scanMu.Lock()
	st.deliverPending(t.Context())
	st.scanMu.Unlock()
	if calls != 1 || len(st.Pending) != 1 || st.Pending[0].Text != "held" {
		t.Fatal("queue lost or blocked")
	}
	st = openStore(file)
	st.setTopicMuted("muted", false)
	st.scanMu.Lock()
	st.deliverPending(t.Context())
	st.scanMu.Unlock()
	if calls != 2 || len(st.Pending) != 0 {
		t.Fatal("held message not delivered")
	}
}

func TestDeletingMutedTopicCancelsItsPendingAndStaleScan(t *testing.T) {
	oldTG, oldHTTP := telegramClient, httpClient
	defer func() { telegramClient = oldTG; httpClient = oldHTTP }()
	telegramClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("deleted muted topic sent a notification")
		return nil, nil
	})}
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("deleted topic snapshot was fetched")
		return nil, nil
	})}
	file := filepath.Join(t.TempDir(), "state.json")
	st := openStore(file)
	removed := Topic{ID: "removed", Name: "old", Muted: true, URL: "https://www.avito.ru/"}
	st.addTopic(removed)
	st.addTopic(Topic{ID: "keep", Muted: true})
	st.setSetting("chat_id", "123")
	st.Pending = []pendingNotification{{TopicID: "removed", Text: "cancel"}, {TopicID: "keep", Text: "keep"}, {Text: "legacy"}}
	st.flush()
	if _, ok := st.delTopic(removed.ID); !ok {
		t.Fatal("topic not deleted")
	}
	st = openStore(file)
	if len(st.Pending) != 2 || st.Pending[0].Text != "keep" || st.Pending[1].Text != "legacy" {
		t.Fatal("deletion did not remove only the associated queue entries")
	}
	if err := scanTopic(context.Background(), st, removed); err != nil {
		t.Fatal(err)
	}
}
