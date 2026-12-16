# Chronos & RELAY

```go
type Counter struct {
	mu    sync.Mutex
	value int
}

func (c *Counter) Increment() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value++          // <- Zugriff 1: Schreiben, geschützt durch c.mu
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
- Startet bei `main`, verfolgt Zeiger und Locksets und meldet Race-Kandidaten

**RELAY**
- Konzept aus einem Paper
- Statische Race-Analyse für große C-Programme
- Bottom-up über den Callgraphen: Zusammenfassungen werden vom Blatt zur Wurzel berechnet und beim Aufruf eingesetzt

Beide arbeiten mit **Locksets**.

---

## Erkennung von Data Races via Lockset

- **Lockset** = Menge der Locks, die beim Zugriff gehalten werden.
- Das Lockset wird aus dem Programmtext hergeleitet.
- Verschiedene Variablen können auf dasselbe Lock zeigen, z. B. `c.mu` und `d.mu`, wenn `d := c` gilt. Das ist ein Aliasproblem.
- Ein Race ist möglich, wenn alle vier Bedingungen gelten:

```go
func (c *Counter) Increment() {
	c.mu.Lock()           // Lockset: {} -> {c.mu}
	defer c.mu.Unlock()   // Lockset: {c.mu} -> {}
	c.value++             // write c.value, Lockset {c.mu}   (G1)
}

func (c *Counter) Reset() {
	c.value = 0           // write c.value, Lockset {}       (G2)  <- BUG
}
```

| Bedingung | Im Beispiel |
| --- | --- |
| Gleiche Speicherstelle | `c.value` in beiden Goroutinen |
| Mindestens ein Schreiben | `c.value++` und `c.value = 0` |
| Nicht geordnet | G1 und G2 sind nicht geordnet |
| Kein gemeinsamer Lock | `{c.mu} ∩ {} = ∅` |

> Disjunkte Locksets sind ein **Hinweis**, kein Beweis.

---

## Das Alias Problem

**Das Problem**
- Ein Race existiert nur, wenn beide Zugriffe **dieselbe Speicherstelle** treffen.
- Statisch wissen wir nicht immer, ob zwei Zeiger auf dasselbe Objekt zeigen.
- Zu grob -> False Positives (z. B. wenn ein Zeiger später auf ein anderes Objekt zeigt).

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

> **Achtung, False Positive:** Die Menge von `p` enthält B, obwohl `p` an dieser Stelle nur auf A zeigt. Die Analyse ignoriert die Reihenfolge und verbindet alle Ziele, die `p` jemals hatte. Ein Zugriff, der in Wirklichkeit nur auf A geht, wird deshalb auch mit einem Zugriff auf B verglichen. So entsteht ein Race-Verdacht, den es zur Laufzeit nicht gibt.

**So findet Chronos damit Races**
- Zugriffe werden nach ihrer Menge gruppiert, z. B. `p.v = 1` → {A, B}
- Pro Gruppe werden Zugriffspaare geprüft: mindestens ein Schreibzugriff, kein gemeinsamer Lock, möglicherweise nebenläufig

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
-> Chronos meldet ein Race, obwohl der Channel die Zugriffe ordnet.

**False Negative:**
- Funktionswert aus einem Channel: `f := <-tasks; go f()`
- Chronos verfolgt `go f()` nur bei bekannten Funktionen und Closures
-> Race wird **übersehen**: `No data races found`

---

## Fazit

- **Locksets:** Ein gemeinsamer Lock schützt. Disjunkte Locksets sind ein Hinweis.
- **Statisch:** Deckt Abläufe ab, die der Test nicht erreicht, leidet aber unter Aliasen und Synchronisation.
- **Chronos:** Findet einfache Mutex-Races, produziert False Positives und Negatives bei Channels.
- **RELAY:** Zeigt mit Zusammenfassungen, wie sich große Analysen skalierbar machen lassen. Auf dem Linux-Kernel (ca. 4,5 Mio. Zeilen) blieben nach Filtern 161 Warnungen, davon 25 von 31 geprüften echte Races.
- Detailliertere Informationen und Beispiele, wie Chronos funktioniert, finden Sie unter: https://github.com/Momolem/Seminar-deadlock-and-data-race-prediction/

![QR-Code zum Repo](qr-repo.png)

## Quellen
- Voung, Jhala, Lerner: *RELAY: Static Race Detection on Millions of Lines of Code*, FSE 2007
- Amit Davidson: *Chronos*, Static Race Detector for Go (github.com/amit-davidson/Chronos)
