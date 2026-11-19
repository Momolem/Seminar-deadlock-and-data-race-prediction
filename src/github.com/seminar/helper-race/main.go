package main

import "sync"

// Goal: a race whose write is inside a helper. Set holds the lock, SetUnlocked
// does not, and both call update. Chronos has to follow the call to see it.
type Store struct {
	mu   sync.Mutex
	data map[string]int
}

func (s *Store) update(key string, v int) {
	s.data[key] = v // BUG: relies on callers to hold s.mu, but one caller does not
}

func (s *Store) Set(key string, v int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.update(key, v)
}

func (s *Store) SetUnlocked(key string, v int) {
	s.update(key, v)
}

func main() {
	s := &Store{data: make(map[string]int)}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.Set("a", 1)
	}()
	go func() {
		defer wg.Done()
		s.SetUnlocked("a", 2)
	}()
	wg.Wait()
}
