package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestOwnerAndCancel(t *testing.T) {
	oldOwner, oldClient := ownerChatID, telegramClient
	defer func() { ownerChatID = oldOwner; telegramClient = oldClient; delete(flows, "123") }()
	ownerChatID = "123"
	calls := 0
	telegramClient = &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) { calls++; return response(`{"ok":true}`), nil })}
	st := openStore(filepath.Join(t.TempDir(), "state.json"))
	st.setSetting("chat_id", "123")
	st.addTopic(Topic{ID: "keep"})
	handleCommand(context.Background(), st, "/start", "456")
	handleCommand(context.Background(), st, "/add", "456")
	handleCallback(context.Background(), st, "del:keep", "456", "callback")
	if st.getSetting("chat_id") != "123" || len(st.topics()) != 1 || calls != 0 {
		t.Fatal("unauthorized access")
	}
	ownerChatID = ""
	handleCommand(context.Background(), st, "/start", "456")
	if calls != 0 {
		t.Fatal("unconfigured owner must deny access")
	}
	ownerChatID = "123"
	handleCommand(context.Background(), st, "/add", "123")
	handleCommand(context.Background(), st, "/cancel@mybot", "123")
	if _, ok := flows["123"]; ok {
		t.Fatal("wizard not cancelled")
	}
}

func TestAvitoURLBoundary(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/?avito.ru", "https://avito.ru.evil.test/", "https://evil.test/avito.ru", "https://user@avito.ru/", "http://avito.ru/", "https://avito.ru:444/", "https://evil.avito.ru/"} {
		if validAvitoURL(raw) {
			t.Errorf("accepted %q", raw)
		}
		u, _ := url.Parse(raw)
		if avitoRedirect(&http.Request{URL: u}, nil) == nil {
			t.Errorf("redirect accepted %q", raw)
		}
	}
	for _, raw := range []string{"https://avito.ru/", "https://www.avito.ru/rossiya?q=phone"} {
		if !validAvitoURL(raw) {
			t.Errorf("rejected %q", raw)
		}
	}
	old := httpClient
	defer func() { httpClient = old }()
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) { t.Fatal("invalid URL reached transport"); return nil, nil })}
	fetch(context.Background(), "http://127.0.0.1/?avito.ru")
}

func TestNotificationRetryAfterRestart(t *testing.T) {
	oldTG, oldHTTP := telegramClient, httpClient
	defer func() { telegramClient = oldTG; httpClient = oldHTTP }()
	attempts := 0
	success := false
	telegramClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		attempts++
		if success {
			return response(`{"ok":true}`), nil
		}
		return response(`{"ok":false}`), nil
	})}
	httpClient = &http.Client{Transport: mockTransport(func(*http.Request) (*http.Response, error) {
		return response(`<div data-marker="item" data-item-id="123"><a href="/phone_123" data-marker="item-title">Phone</a><meta itemprop="price" content="100"></div>`), nil
	})}
	path := filepath.Join(t.TempDir(), "state.json")
	st := openStore(path)
	st.setSetting("chat_id", "123")
	st.see("topic", "old", 200)
	topic := Topic{ID: "topic", URL: "https://www.avito.ru/"}
	st.addTopic(topic)
	scanTopic(context.Background(), st, topic)
	if attempts != 1 || len(st.Pending) != 1 {
		t.Fatal("failed notification not queued")
	}
	st = openStore(path)
	if len(st.Pending) != 1 {
		t.Fatal("queue lost on restart")
	}
	success = true
	scanTopic(context.Background(), st, topic)
	if attempts != 2 || len(st.Pending) != 0 {
		t.Fatal("retry failed or notification duplicated")
	}
	st = openStore(path)
	if len(st.Pending) != 0 {
		t.Fatal("acknowledgment not persisted")
	}
}

func TestDeletedTopicsStayDeleted(t *testing.T) {
	old := topicsFile
	defer func() { topicsFile = old }()
	dir := t.TempDir()
	topicsFile = filepath.Join(dir, "topics.json")
	if err := os.WriteFile(topicsFile, []byte(`{"topics":[{"id":"seed"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	s := openStore(path)
	s.seedIfEmpty()
	s.delTopic("seed")
	s = openStore(path)
	s.seedIfEmpty()
	if len(s.topics()) != 0 {
		t.Fatal("deleted topics restored")
	}
}
