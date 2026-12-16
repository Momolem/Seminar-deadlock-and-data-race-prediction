package main

type X struct{ v int }

func main() {
	a := &X{} // Objekt A
	b := &X{} // Objekt B

	p := a // p zeigt auf A
	if len(b.String()) > 0 {
		p = b // p zeigt auf B
	}
	println(a.v, b.v, p.v)
}

func (x *X) String() string { return "" }
