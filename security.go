package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Only an explicitly configured private chat may control this single-owner bot.
func authorized(chatID string) bool { return ownerChatID != "" && chatID == ownerChatID }

func validAvitoURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return false
	}
	host := strings.ToLower(u.Host)
	return host == "avito.ru" || host == "www.avito.ru"
}

func avitoRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 || !validAvitoURL(req.URL.String()) {
		return fmt.Errorf("redirect outside allowed Avito origins")
	}
	return nil
}

type pendingNotification struct {
	TopicID string `json:"topic_id,omitempty"`
	Text    string `json:"text"`
	Preview bool   `json:"preview"`
}

// Caller holds scanMu. Persist before delivery; retain failed messages across restarts.
// Delivery is at least once: a crash after Telegram accepted a message may duplicate it.
func (s *Store) deliverPending() {
	for {
		s.mu.Lock()
		if len(s.Pending) == 0 {
			s.mu.Unlock()
			return
		}
		index := -1
		for i, pending := range s.Pending {
			if !s.topicMutedLocked(pending.TopicID) {
				index = i
				break
			}
		}
		if index < 0 {
			s.mu.Unlock()
			return
		}
		n := s.Pending[index]
		s.mu.Unlock()
		if !notify(s, n.Text, n.Preview) {
			return
		}
		s.mu.Lock()
		s.Pending = append(s.Pending[:index], s.Pending[index+1:]...)
		s.save()
		s.mu.Unlock()
		time.Sleep(time.Second)
	}
}
