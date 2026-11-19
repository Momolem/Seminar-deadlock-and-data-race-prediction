package main

import "sync"

// Goal: a clear data race that uses sync.Mutex. Increment locks, Reset does
// not, so the two goroutines race. Chronos should catch this.
type Counter struct {
	mu    sync.Mutex
	value int
}

func (c *Counter) Increment() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value++
}

func (c *Counter) Reset() {
	c.value = 0 // BUG: missing c.mu.Lock()
}

func main() {
	c := &Counter{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		c.Increment()
	}()
	go func() {
		defer wg.Done()
		c.Reset()
	}()
	wg.Wait()
}
