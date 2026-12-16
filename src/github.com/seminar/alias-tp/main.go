package main

import "sync"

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
	c.value = 0 // kein Lock
}

func main() {
	c := &Counter{} // Objekt A
	q := c          // q ist ein Alias von c
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		c.Increment() // schreibt c.value, Lockset {c.mu}
	}()
	go func() {
		defer wg.Done()
		q.Reset() // schreibt q.value, Lockset {}
	}()
	wg.Wait()
}
