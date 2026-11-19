package main

// Goal: false positive on channel synchronization. The send and receive order
// the write before the read, so there is no data race. Chronos does not treat
// channels as synchronization and reports one anyway.
func main() {
	x := 0
	done := make(chan struct{})

	go func() {
		x = 1
		done <- struct{}{}
	}()

	<-done
	println(x)
}
