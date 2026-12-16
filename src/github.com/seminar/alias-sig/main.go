package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func locked(c *Counter) {
	c.mu.Lock()
	c.value = 1 // Lockset {c.mu}
	c.mu.Unlock()
}

func unlocked(c *Counter) {
	c.value = 2 // Lockset {}
}

func main() {
	c := &Counter{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		locked(c)
	}()
	go func() {
		defer wg.Done()
		unlocked(c) // echtes Race mit locked(c)
	}()
	wg.Wait()
}
