package main

import (
	"context"
	"fmt"
	"time"
)

// Runs only the watcher; Telegram command polling is intentionally absent.
func checkOnce(ctx context.Context, st *Store) error {
	topics := st.topics()
	if len(topics) == 0 || len(topics) > 30 {
		return fmt.Errorf("разовый режим требует от 1 до 30 тем")
	}
	failed := 0
	for i, topic := range topics {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := scanTopic(ctx, st, topic); err != nil {
			failed++
		}
		if i < len(topics)-1 && !sleepCtx(ctx, 3*time.Second) {
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	st.scanMu.Lock()
	st.deliverPending(ctx)
	st.scanMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	st.mu.Lock()
	pending := 0
	for _, notification := range st.Pending {
		if !st.topicMutedLocked(notification.TopicID) {
			pending++
		}
	}
	st.mu.Unlock()
	if failed > 0 || pending > 0 {
		return fmt.Errorf("проверка не завершена: ошибок источника %d, уведомлений в очереди %d", failed, pending)
	}
	return nil
}
