package main

import (
	"fmt"
	"html"
	"strings"
	"time"
)

func (s *Store) setTopicMuted(id string, muted bool) bool {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Topics {
		if s.Topics[i].ID == id {
			s.Topics[i].Muted = muted
			s.save()
			return true
		}
	}
	return false
}

func (s *Store) topicMutedLocked(id string) bool {
	for _, topic := range s.Topics {
		if topic.ID == id {
			return topic.Muted
		}
	}
	return false
}

func (s *Store) recordTopicCheck(id string, result error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Topics {
		if s.Topics[i].ID != id {
			continue
		}
		s.Topics[i].LastChecked = time.Now().UTC().Format(time.RFC3339)
		s.Topics[i].LastResult = "Успешно"
		if result != nil {
			s.Topics[i].LastResult = truncate(result.Error(), 180)
		}
		s.save()
		return
	}
}

func topicCard(topic Topic) string {
	var text strings.Builder
	fmt.Fprintf(&text, "<b>%s</b>\n", html.EscapeString(topic.Name))
	if validAvitoURL(topic.URL) {
		fmt.Fprintf(&text, "<a href=\"%s\">Открыть поиск</a>\n", html.EscapeString(topic.URL))
	}
	if topic.MinPrice > 0 {
		fmt.Fprintf(&text, "Цена от %s\n", fmtPrice(topic.MinPrice))
	}
	if topic.MaxPrice > 0 {
		fmt.Fprintf(&text, "Цена до %s\n", fmtPrice(topic.MaxPrice))
	}
	if len(topic.Include) > 0 {
		fmt.Fprintf(&text, "Включать: %s\n", html.EscapeString(strings.Join(topic.Include, ", ")))
	}
	if len(topic.Exclude) > 0 {
		fmt.Fprintf(&text, "Исключать: %s\n", html.EscapeString(strings.Join(topic.Exclude, ", ")))
	}
	if topic.Muted {
		text.WriteString("Уведомления выключены; поиск продолжает проверяться.\n")
	} else {
		text.WriteString("Уведомления включены.\n")
	}
	if topic.LastChecked == "" {
		text.WriteString("Ещё не проверялось.")
	} else {
		fmt.Fprintf(&text, "Последняя проверка: %s\n%s", html.EscapeString(topic.LastChecked), html.EscapeString(topic.LastResult))
	}
	return text.String()
}

func sendTopicCard(st *Store, id, chatID string) {
	for _, topic := range st.topics() {
		if topic.ID != id {
			continue
		}
		label, action := "Выключить уведомления", "mute:"
		if topic.Muted {
			label, action = "Включить уведомления", "unmute:"
		}
		send(chatID, topicCard(topic), inlineKeyboard([]map[string]any{btn(label, action+id)}, []map[string]any{btn("К темам", "list"), btn("Удалить тему", "del:"+id)}))
		return
	}
	send(chatID, "Тема уже удалена.", mainMenu())
}
