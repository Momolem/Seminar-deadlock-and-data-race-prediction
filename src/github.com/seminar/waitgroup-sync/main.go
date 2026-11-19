package main

import "sync"

// Goal: false positive on WaitGroup synchronization. Done and Wait order the
// write before the read, so there is no data race. Chronos does not treat a
// WaitGroup as synchronization and reports one anyway.
func main() {
	x := 0
	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		x = 1
	}()

	wg.Wait()
	println(x)
}
