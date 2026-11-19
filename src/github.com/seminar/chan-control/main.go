package main

// Goal: control for chan-missed. The same race, but the goroutine is a closure
// literal. Chronos can follow that, so it should report the race.
func main() {
	x := 0
	done := make(chan struct{})

	go func() {
		x = 2
		done <- struct{}{}
	}()

	x = 1 // races with x = 2 inside the goroutine
	<-done
	println(x)
}
