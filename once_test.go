package main

import (
	"context"
	"path/filepath"
	"testing"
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
