package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func id(c *Counter) *Counter {
	return c
}

func main() {
	x := &Counter{} // Objekt A
	y := &Counter{} // Objekt B

	a := id(x) // a zeigt auf A
	b := id(y) // b zeigt auf B

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		a.value = 1 // schreibt A.value, Lockset {}
	}()
	go func() {
		defer wg.Done()
		b.value = 2 // schreibt B.value, Lockset {}
	}()
	wg.Wait()
}
