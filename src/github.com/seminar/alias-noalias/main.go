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
	p = y
	_ = p
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		x.value = 1
	}()
	go func() {
		defer wg.Done()
		y.value = 2
	}()
	wg.Wait()
}
