package driver

import (
	"fmt"
	"sort"
	"sync"
)

var (
	mu       sync.Mutex
	registry = map[string]func() Router{}
)

// Register adds a driver. newFn must return a fresh instance each time, so a
// login session from one detection never carries into the next.
// Drivers call Register from an init function. A duplicate id panics, since
// that is a programming mistake.
func Register(id string, newFn func() Router) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := registry[id]; ok {
		panic(fmt.Sprintf("driver %q registered twice", id))
	}
	registry[id] = newFn
}

// All returns a fresh instance of every registered driver, sorted by id.
func All() []Router {
	mu.Lock()
	defer mu.Unlock()
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Router, 0, len(ids))
	for _, id := range ids {
		out = append(out, registry[id]())
	}
	return out
}
