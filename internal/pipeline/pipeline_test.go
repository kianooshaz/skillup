package pipeline

import (
	"context"
	"testing"
)

func TestPipelineNoCheckEmitsItemsAndResult(t *testing.T) {
	dir := t.TempDir()
	var events []Event
	for ev := range Run(context.Background(), Options{Cwd: dir, NoCheck: true}) {
		events = append(events, ev)
	}
	seenItems, seenResult := false, false
	for _, ev := range events {
		switch ev.Type {
		case "items":
			seenItems = true
		case "result":
			seenResult = true
			if ev.Err != nil {
				t.Fatalf("unexpected result error: %v", ev.Err)
			}
		}
	}
	if !seenItems || !seenResult {
		t.Fatalf("expected items and result events, got %+v", events)
	}
}

func TestPipelineCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ch := Run(ctx, Options{Cwd: t.TempDir(), NoCheck: true})
	for range ch {
	}
}
