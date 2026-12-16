package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func main() {
	x := &Counter{}
	y := &Counter{}
	p := x
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		p.value = 1
	}()
	p = y
	go func() {
		defer wg.Done()
		p.value = 2
	}()
	wg.Wait()
}
