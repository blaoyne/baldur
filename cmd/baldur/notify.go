package main

import (
	"sync"
	"time"
)

// notifier – „stan się zmienił”, najwyżej co 150 ms (apt potrafi sypać setkami linii).
type notifier struct {
	mu   sync.Mutex
	subs map[int]func()
	n    int
	ch   chan struct{}
}

func newNotifier() *notifier {
	nt := &notifier{subs: map[int]func(){}, ch: make(chan struct{}, 1)}
	go func() {
		for range nt.ch {
			nt.mu.Lock()
			fs := make([]func(), 0, len(nt.subs))
			for _, f := range nt.subs {
				fs = append(fs, f)
			}
			nt.mu.Unlock()
			for _, f := range fs {
				f()
			}
			time.Sleep(150 * time.Millisecond)
		}
	}()
	return nt
}

func (nt *notifier) poke() {
	select {
	case nt.ch <- struct{}{}:
	default:
	}
}

func (nt *notifier) sub(f func()) func() {
	nt.mu.Lock()
	nt.n++
	id := nt.n
	nt.subs[id] = f
	nt.mu.Unlock()
	return func() { nt.mu.Lock(); delete(nt.subs, id); nt.mu.Unlock() }
}

// count – ile przeglądarek / okien patrzy teraz na stan
func (nt *notifier) count() int {
	nt.mu.Lock()
	defer nt.mu.Unlock()
	return len(nt.subs)
}
