package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func write(q *Counter, v int) {
	q.value = v
}

func main() {
	x := &Counter{}
	y := &Counter{}
	p := x
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		write(p, 1)
	}()
	p = y
	go func() {
		defer wg.Done()
		write(p, 2)
	}()
	wg.Wait()
}
