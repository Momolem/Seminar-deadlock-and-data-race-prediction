package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func write(q *Counter, v int, wg *sync.WaitGroup) {
	defer wg.Done()
	q.value = v
}

func main() {
	x := &Counter{}
	y := &Counter{}
	p := x
	var wg sync.WaitGroup
	wg.Add(2)
	go write(p, 1, &wg)
	p = y
	go write(p, 2, &wg)
	wg.Wait()
}
