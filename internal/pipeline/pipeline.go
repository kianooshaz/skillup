// Package pipeline loads installed skills and checks for updates in the background.
package pipeline

import (
	"context"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/manager"
	"github.com/kianooshaz/skillup/internal/skill"
)

// Options configures a load run.
type Options struct {
	Global      bool
	Cwd         string
	AgentFilter []agent.AgentType
	NoCheck     bool
}

// Event is sent over the pipeline channel. Progress events keep the UI informed,
// an "items" event delivers the initial list, and a terminal "result"/"error"
// event finishes the run.
type Event struct {
	Type  string // "progress", "items", "result", "error"
	Stage string // "discovering", "checking", "done"
	Item  string
	Done  int
	Total int
	Items []skill.InstalledSkill
	Err   error
}

// Run starts the loading pipeline and streams events on the returned channel.
func Run(ctx context.Context, opts Options) <-chan Event {
	ch := make(chan Event, 16)
	go func() {
		defer close(ch)
		send := func(ev Event) bool {
			select {
			case ch <- ev:
				return true
			case <-ctx.Done():
				return false
			}
		}
		send(Event{Type: "progress", Stage: "discovering", Item: "Discovering installed skills..."})
		items, err := skill.ListInstalled(skill.ListOptions{
			Global:      opts.Global,
			Cwd:         opts.Cwd,
			AgentFilter: opts.AgentFilter,
		})
		if err != nil {
			send(Event{Type: "error", Err: err})
			return
		}
		if !send(Event{Type: "items", Stage: "discovering", Items: items}) {
			return
		}
		if opts.NoCheck {
			send(Event{Type: "result", Stage: "done", Items: items})
			return
		}
		if len(items) > 0 {
			send(Event{Type: "progress", Stage: "checking", Item: "Checking for updates...", Total: len(items)})
		}
		checked, err := manager.CheckUpdates(ctx, manager.CheckOptions{Global: opts.Global, Cwd: opts.Cwd}, func(stage, item string, done, total int) {
			send(Event{Type: "progress", Stage: stage, Item: item, Done: done, Total: total})
		})
		if err != nil {
			send(Event{Type: "result", Stage: "done", Items: items, Err: err})
			return
		}
		send(Event{Type: "result", Stage: "done", Items: checked})
	}()
	return ch
}
