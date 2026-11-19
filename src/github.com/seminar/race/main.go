package main

// Goal: sanity check that Chronos is running. Two writes to a.X with no
// synchronization. Chronos should report the race.

type A struct {
	X int
}

func main() {
	a := A{}
	go func() {
		a.X = 1
	}()
	a.X = 2
}
