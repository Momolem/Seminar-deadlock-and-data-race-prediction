package main

// Goal: a real data race next to a channel. The receive orders x = 1 before
// the read, but not x = 2. Chronos reports both, so it cannot tell the ordered
// access from the racy one.
func main() {
	x := 0
	done := make(chan struct{})

	go func() {
		x = 1
		done <- struct{}{}
		x = 2 // BUG: not synchronized with the read in main
	}()

	<-done
	println(x)
}
