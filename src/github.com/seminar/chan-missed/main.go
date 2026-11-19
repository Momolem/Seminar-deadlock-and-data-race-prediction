package main

// Goal: a real race that Chronos misses. The goroutine is a function value
// received from a channel and started with go f(). Chronos only follows go on
// a known function or a closure literal, so it never sees the write inside.
func main() {
	x := 0
	tasks := make(chan func(), 1)
	done := make(chan struct{})

	tasks <- func() {
		x = 2
		done <- struct{}{}
	}

	f := <-tasks
	go f()

	x = 1 // races with x = 2 inside the goroutine
	<-done
	println(x)
}
