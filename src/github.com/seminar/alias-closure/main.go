package main

import "sync"

type Counter struct {
	mu    sync.Mutex
	value int
}

func main() {
	x := &Counter{} // Objekt A
	y := &Counter{} // Objekt B

	p := x // p zeigt jetzt auf A
	var wg sync.WaitGroup
	wg.Add(2)

	go func(q *Counter) { // G1 bekommt A übergeben
		defer wg.Done()
		q.value = 1 // schreibt A.value, Lockset {}
	}(p)

	p = y // ab hier zeigt p auf B

	go func(q *Counter) { // G2 bekommt B übergeben
		defer wg.Done()
		q.value = 2 // schreibt B.value, Lockset {}
	}(p)

	wg.Wait()
}
