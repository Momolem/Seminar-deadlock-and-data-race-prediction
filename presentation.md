# Chronos & RELAY

```go
type Counter struct {
	mu    sync.Mutex
	value int
}

func (c *Counter) Increment() {
	c.mu.Lock()
	c.value++          // <- Zugriff 1: Schreiben, geschützt durch c.mu
	c.mu.Unlock()
}

func (c *Counter) Reset() {
	c.value = 0        // <- Zugriff 2: Schreiben, KEIN Lock  <- BUG
}

func main() {
	c := &Counter{}
	var wg sync.WaitGroup
	wg.Add(2)

	go func() { defer wg.Done(); c.Increment() }()  // G1
	go func() { defer wg.Done(); c.Reset() }()      // G2

	wg.Wait()
}
```

## Was ist ein Data Race
- Welche Art von Bug steckt hier? **Ein Data Race.**


Zwei Threads greifen auf dieselbe Speicherstelle zu, und:

- mindestens ein Zugriff ist ein **Schreibzugriff**
- die Zugriffe sind **nicht ausreichend synchronisiert**

> Im Beispiel: Die beiden markierten Stellen (`c.value++` und `c.value = 0`) sind das Race.

## Einordnung

**Chronos**
- Statischer Race-Detektor für Go: Das Programm wird nicht ausgeführt, der Quelltext wird zur Compile-Zeit analysiert
- Ausgehend von `main` werden Speicherzugriffe mit ihren Locksets erfasst, über eine Points-to-Analyse nach Aliasing gruppiert und Konfliktpaare als Race-Kandidaten gemeldet

Chronos-Ausgabe für das Beispiel (gekürzt):

```
Potential race condition:
 Access1: c.value++
 Access2: c.value = 0 // BUG: missing c.mu.Lock()
```

**RELAY**
- Konzept aus einem Paper
- Statische Race-Analyse für große C-Programme
- Fokus auf Performance / Parallelisierungsmöglichkeit
- Bottom-up über den Callgraphen: Zusammenfassungen (basierend auf Locksets) werden vom Blatt zur Wurzel berechnet und beim Aufruf eingesetzt

Beide arbeiten mit **Locksets**.

---

## Erkennung von Data Races via Lockset

- **Lockset** = Menge der Locks, die beim Zugriff auf eine Speicherstelle gehalten werden.
- Das Lockset wird aus dem Programmtext hergeleitet.

```go
func (c *Counter) Increment() {
	c.mu.Lock()           // Lockset: {} -> {c.mu}
	c.value++             // write c.value, Lockset {c.mu}   (G1)
	c.mu.Unlock()   	  // Lockset: {c.mu} -> {}
}

func (counter *Counter) Reset() {
	counter.value = 0           // write counter.value, Lockset {}       (G2)  <- BUG
}
```

- Ein Race ist möglich, wenn alle vier Bedingungen gelten:

| Bedingung | Im Beispiel |
| --- | --- |
| Gleiche Speicherstelle | `c.value` in beiden Goroutinen |
| Mindestens ein Schreiben | `c.value++` und `c.value = 0` |
| Nicht geordnet | G1 und G2 sind nicht geordnet |
| Kein gemeinsamer Lock | `{c.mu} ∩ {} = ∅` |

> Disjunkte Locksets sind ein **Hinweis** auf eine Race Condition, kein Beweis.

- Wie erkenne ich Verweise auf die selbe Speicherstelle bei einer statischen Analyse? -> Alias Problem

---

## Das Alias Problem

**Das Problem**
- Ein Race existiert nur, wenn beide Zugriffe **dieselbe Speicherstelle** treffen.
- Statisch wissen wir nicht immer, ob zwei Zeiger auf dasselbe Objekt zeigen.

**Beispiel:**
```go
a := &X{} // Objekt A
b := &X{} // Objekt B

p := a    // p zeigt auf A
if cond {
	p = b // oder p zeigt auf B
}
p.v = 1   // auf welches Objekt wird geschrieben?
```

### Chronos
- Chronos nutzt das Go-Paket `golang.org/x/tools/go/pointer`, das die **Andersen-Analyse** implementiert.
- Jeder Zeiger hat seine eigene Objektmenge
- `p = b`: Die Menge von `p` wächst um die Objekte von `b`
- Die Reihenfolge wird ignoriert: `p` enthält A und B -> Fehlalarm möglich

```go
a := &X{} // a: {A}
b := &X{} // b: {B}

p := a    // p: {A}
if cond {
	p = b // p: {A, B}, Reihenfolge ignoriert
}
p.v = 1   // Schreibzugriff auf {A, B}
          // a und b bleiben getrennt: {A} und {B}
```

**So findet Chronos damit Races**
- Zugriffe werden nach ihrer Menge gruppiert, z. B. `p.v = 1` → {A, B}
- Pro Gruppe werden Zugriffspaare geprüft: mindestens ein Schreibzugriff, kein gemeinsamer Lock, möglicherweise nebenläufig

> **Überapproximation -> False Positive:** 
> - Die Menge von `p` enthält B, obwohl `p` an dieser Stelle nur auf A zeigt.
> - Die Analyse ignoriert die Reihenfolge und verbindet alle Ziele, die `p` jemals hatte. 
> - Ein Zugriff, der in Wirklichkeit nur auf A geht, wird deshalb auch mit einem Zugriff auf B verglichen. 
> 
> -> So entsteht ein Race-Verdacht, den es zur Laufzeit nicht gibt.


---

## False Positives vs. False Negatives

- **False Positive:** Das Tool meldet ein Race, das im Programm in Wahrheit nicht vorkommt.
- **False Negative:** Ein echtes Race wird vom Tool nicht gemeldet.

**Gründe für False Positives:**
- **Aliase** werden ungenau bestimmt
- **Synchronisation** wird nicht vollständig behandelt: Channels und WaitGroups fehlen

```go
func main() {
	x := 0
	done := make(chan struct{})

	go func() {
		x = 1               // Zugriff 1
		done <- struct{}{}  // Channel synchronisiert hier
	}()

	<-done
	println(x)              // Zugriff 2
}
```

Chronos meldet ein Race, obwohl der Channel die Zugriffe ordnet:

```
Potential race condition:
 Access1: x = 1
 Access2: println(x)
```

**False Negative:**
- Funktionswert aus einem Channel: `f := <-tasks; go f()`
- Chronos verfolgt `go f()` nur bei bekannten Funktionen und Closures
-> Race wird **übersehen**: `No data races found`
- Beispiel im Repo: [chan-missed](https://github.com/Momolem/Seminar-deadlock-and-data-race-prediction/tree/main/src/github.com/seminar/chan-missed)

---

## Fazit

- Statische Analyse deckt Abläufe ab, die Tests nicht erreichen, muss dafür aber approximieren.
- Das Aliasproblem ist die zentrale Herausforderung. Chronos begegnet ihm mit einer Andersen-Analyse, die durch überapproximation Fehlmeldungen erzeugen kann.
- Jede Ungenauigkeit beim Aliasing oder Bilden der Locksets kann zu einer Fehlmeldung führen.

---

### Weiterführend

Während der Ausarbeitung habe ich mich tiefer mit den Themen beschäftigt. Dort finden Sie:

- eine ausführlichere Beschreibung, wie Chronos funktioniert, mit weiteren Beispielen: https://github.com/Momolem/Seminar-deadlock-and-data-race-prediction/
- eine inhaltliche Zusammenfassung von RELAY 
- eine tiefere Erklärung der Aliasanalyse, einschließlich der Steensgaard-Analyse, in der Ausarbeitung

![QR-Code zum Repo](qr-repo.png)

## Quellen
- Voung, Jhala, Lerner: *RELAY: Static Race Detection on Millions of Lines of Code*, FSE 2007
- Amit Davidson: *Chronos*, Static Race Detector for Go (github.com/amit-davidson/Chronos)
